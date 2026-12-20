use std::io::{BufWriter, Write};

const LINES: u64 = 3_000_000;
const MOD: u64 = 1_000_000_007;

fn main() {
    let stdout = std::io::stdout();
    let mut out = BufWriter::new(stdout.lock());
    let mut h: u64 = 0;
    for i in 0..LINES {
        h = (h * 31 + i) % MOD;
        writeln!(out, "{}", h).unwrap();
    }
}
