package optimize

// Pipelines for the optimization levels. The exact lists are documented in
// docs/compiler/optimization.md; a test checks that every name exists.

var o1 = []string{
	"unreachable", "dse", "mem2reg",
	"sccp", "simplify", "dce", "simplifycfg",
}

var o2 = []string{
	"unreachable", "dse", "mem2reg",
	"sccp", "simplify", "dce", "simplifycfg",
	"ipcp", "tailrec", "inline",
	"sccp", "simplify", "cse", "ranges", "simplify", "licm",
	"simplifycfg", "dce",
}

var o3 = []string{
	"unreachable", "dse", "mem2reg",
	"sccp", "simplify", "dce", "simplifycfg",
	"ipcp", "tailrec", "inline",
	"sccp", "simplify", "cse", "ranges", "simplify", "dce", "simplifycfg",
	"ipcp", "inline",
	"sccp", "simplify", "cse", "ranges", "simplify", "licm",
	"simplifycfg", "dce",
}

// PipelineFor returns the pass list of an optimization level (0..3).
func PipelineFor(level int) []string {
	switch {
	case level <= 0:
		return []string{}
	case level == 1:
		return append([]string(nil), o1...)
	case level == 2:
		return append([]string(nil), o2...)
	}
	return append([]string(nil), o3...)
}
