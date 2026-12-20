const STEPS: u64 = 300_000_000;
const MOD: u64 = 1_000_000_007;

fn main() {
    let mut h: u64 = 0;
    for i in 0..STEPS {
        h = (h * 31 + i) % MOD;
    }
    println!("{}", h);
}
