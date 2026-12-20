const LIMIT: u64 = 3_000_000;

fn main() {
    let mut best: u64 = 0;
    let mut best_steps: u64 = 0;
    for start in 1..LIMIT {
        let mut n = start;
        let mut steps: u64 = 0;
        while n != 1 {
            if n % 2 == 0 {
                n = n / 2;
            } else {
                n = 3 * n + 1;
            }
            steps += 1;
        }
        if steps > best_steps {
            best = start;
            best_steps = steps;
        }
    }
    println!("{}", best);
    println!("{}", best_steps);
}
