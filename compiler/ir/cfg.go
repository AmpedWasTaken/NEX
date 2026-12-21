package ir

// Control-flow graph and dominance analysis.
//
// A CFG is a snapshot: it describes the function at the time it was built
// and must be rebuilt after a pass changes blocks or terminators. Building
// one is linear in the number of blocks and edges; dominators use the
// iterative algorithm of Cooper, Harvey and Kennedy ("A Simple, Fast
// Dominance Algorithm", 2001), which is near-linear on the reducible graphs
// that structured NEX code produces.

// CFG holds predecessor/successor lists, a reverse post-order of the
// reachable blocks, and the dominator tree.
type CFG struct {
	Func  *Func
	Succs map[*Block][]*Block
	Preds map[*Block][]*Block
	// RPO lists the blocks reachable from the entry in reverse post-order:
	// every block appears after its dominators.
	RPO   []*Block
	order map[*Block]int // index in RPO; absent if unreachable

	idom      map[*Block]*Block
	children  map[*Block][]*Block
	pre, post map[*Block]int // dominator-tree DFS numbering
}

// NewCFG builds the CFG and dominator tree of f.
func NewCFG(f *Func) *CFG {
	g := &CFG{
		Func:  f,
		Succs: make(map[*Block][]*Block, len(f.Blocks)),
		Preds: make(map[*Block][]*Block, len(f.Blocks)),
		order: make(map[*Block]int, len(f.Blocks)),
	}
	for _, b := range f.Blocks {
		ss := Successors(b.Term)
		// A branch whose two targets are the same block is one edge.
		if len(ss) == 2 && ss[0] == ss[1] {
			ss = ss[:1]
		}
		g.Succs[b] = ss
		for _, s := range ss {
			g.Preds[s] = append(g.Preds[s], b)
		}
	}
	if len(f.Blocks) == 0 {
		return g
	}
	// Iterative DFS post-order from the entry.
	var post []*Block
	visited := make(map[*Block]bool, len(f.Blocks))
	type frame struct {
		b *Block
		i int
	}
	stack := []frame{{f.Blocks[0], 0}}
	visited[f.Blocks[0]] = true
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		ss := g.Succs[top.b]
		if top.i < len(ss) {
			s := ss[top.i]
			top.i++
			if !visited[s] {
				visited[s] = true
				stack = append(stack, frame{s, 0})
			}
			continue
		}
		post = append(post, top.b)
		stack = stack[:len(stack)-1]
	}
	g.RPO = make([]*Block, len(post))
	for i, b := range post {
		g.RPO[len(post)-1-i] = b
	}
	for i, b := range g.RPO {
		g.order[b] = i
	}
	g.computeDominators()
	return g
}

// Reachable reports whether b can be reached from the entry block.
func (g *CFG) Reachable(b *Block) bool {
	_, ok := g.order[b]
	return ok
}

// Order returns b's index in reverse post-order, or -1 if unreachable.
func (g *CFG) Order(b *Block) int {
	if i, ok := g.order[b]; ok {
		return i
	}
	return -1
}

func (g *CFG) computeDominators() {
	n := len(g.RPO)
	idom := make([]int, n) // by RPO index; -1 = undefined
	for i := range idom {
		idom[i] = -1
	}
	idom[0] = 0
	intersect := func(a, b int) int {
		for a != b {
			for a > b {
				a = idom[a]
			}
			for b > a {
				b = idom[b]
			}
		}
		return a
	}
	for changed := true; changed; {
		changed = false
		for i := 1; i < n; i++ {
			b := g.RPO[i]
			newIdom := -1
			for _, p := range g.Preds[b] {
				pi, ok := g.order[p]
				if !ok || idom[pi] == -1 {
					continue // unreachable or not yet processed
				}
				if newIdom == -1 {
					newIdom = pi
				} else {
					newIdom = intersect(pi, newIdom)
				}
			}
			if newIdom != -1 && idom[i] != newIdom {
				idom[i] = newIdom
				changed = true
			}
		}
	}
	g.idom = make(map[*Block]*Block, n)
	g.children = make(map[*Block][]*Block, n)
	for i := 1; i < n; i++ {
		d := g.RPO[idom[i]]
		g.idom[g.RPO[i]] = d
		g.children[d] = append(g.children[d], g.RPO[i])
	}
	// Number the dominator tree so that Dominates is O(1).
	g.pre = make(map[*Block]int, n)
	g.post = make(map[*Block]int, n)
	clock := 0
	type frame struct {
		b *Block
		i int
	}
	stack := []frame{{g.RPO[0], 0}}
	g.pre[g.RPO[0]] = clock
	clock++
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		cs := g.children[top.b]
		if top.i < len(cs) {
			c := cs[top.i]
			top.i++
			g.pre[c] = clock
			clock++
			stack = append(stack, frame{c, 0})
			continue
		}
		g.post[top.b] = clock
		clock++
		stack = stack[:len(stack)-1]
	}
}

// Idom returns the immediate dominator of b, or nil for the entry block and
// unreachable blocks.
func (g *CFG) Idom(b *Block) *Block { return g.idom[b] }

// DomChildren returns the blocks whose immediate dominator is b.
func (g *CFG) DomChildren(b *Block) []*Block { return g.children[b] }

// Dominates reports whether a dominates b (every path from the entry to b
// passes through a). A block dominates itself. Unreachable blocks dominate
// nothing and are dominated by nothing.
func (g *CFG) Dominates(a, b *Block) bool {
	pa, ok1 := g.pre[a]
	pb, ok2 := g.pre[b]
	if !ok1 || !ok2 {
		return false
	}
	return pa <= pb && g.post[b] <= g.post[a]
}

// Frontiers computes the dominance frontier of every reachable block: the
// blocks where a's dominance ends (Cytron et al.).
func (g *CFG) Frontiers() map[*Block][]*Block {
	df := make(map[*Block][]*Block, len(g.RPO))
	seen := make(map[[2]*Block]bool)
	for _, b := range g.RPO {
		preds := g.Preds[b]
		if len(preds) < 2 {
			continue
		}
		for _, p := range preds {
			if !g.Reachable(p) {
				continue
			}
			for r := p; r != nil && r != g.idom[b]; r = g.idom[r] {
				if !seen[[2]*Block{r, b}] {
					seen[[2]*Block{r, b}] = true
					df[r] = append(df[r], b)
				}
			}
		}
	}
	return df
}

// Loop is a natural loop: a header and the blocks that can reach a back
// edge to it without passing through the header.
type Loop struct {
	Header *Block
	// Latches are the sources of back edges (blocks dominated by the
	// header that jump to it).
	Latches []*Block
	Blocks  map[*Block]bool
	// Exits are blocks outside the loop with a predecessor inside it.
	Exits  []*Block
	Parent *Loop
	Depth  int // 1 for outermost loops
}

// Contains reports whether b belongs to the loop.
func (l *Loop) Contains(b *Block) bool { return l.Blocks[b] }

// Loops finds the natural loops of the function, outermost first. Loops
// sharing a header are merged. Irreducible cycles (none are produced from
// NEX source) are not reported as loops.
func (g *CFG) Loops() []*Loop {
	byHeader := map[*Block]*Loop{}
	var loops []*Loop
	for _, b := range g.RPO {
		for _, s := range g.Succs[b] {
			if !g.Dominates(s, b) {
				continue
			}
			l := byHeader[s]
			if l == nil {
				l = &Loop{Header: s, Blocks: map[*Block]bool{s: true}}
				byHeader[s] = l
				loops = append(loops, l)
			}
			l.Latches = append(l.Latches, b)
			work := []*Block{b}
			for len(work) > 0 {
				x := work[len(work)-1]
				work = work[:len(work)-1]
				if l.Blocks[x] {
					continue
				}
				l.Blocks[x] = true
				for _, p := range g.Preds[x] {
					if g.Reachable(p) {
						work = append(work, p)
					}
				}
			}
		}
	}
	// Nesting: the parent is the smallest other loop containing the header.
	for _, l := range loops {
		for _, o := range loops {
			if o != l && o.Blocks[l.Header] && len(o.Blocks) > len(l.Blocks) {
				if l.Parent == nil || len(o.Blocks) < len(l.Parent.Blocks) {
					l.Parent = o
				}
			}
		}
	}
	for _, l := range loops {
		for p := l; p != nil; p = p.Parent {
			l.Depth++
		}
		seen := map[*Block]bool{}
		for _, b := range g.RPO {
			if !l.Blocks[b] {
				continue
			}
			for _, s := range g.Succs[b] {
				if !l.Blocks[s] && !seen[s] {
					seen[s] = true
					l.Exits = append(l.Exits, s)
				}
			}
		}
	}
	// Outermost first, then by header position, for deterministic output.
	sortLoops(loops, g)
	return loops
}

func sortLoops(loops []*Loop, g *CFG) {
	less := func(a, b *Loop) bool {
		if a.Depth != b.Depth {
			return a.Depth < b.Depth
		}
		return g.order[a.Header] < g.order[b.Header]
	}
	for i := 1; i < len(loops); i++ {
		for j := i; j > 0 && less(loops[j], loops[j-1]); j-- {
			loops[j], loops[j-1] = loops[j-1], loops[j]
		}
	}
}
