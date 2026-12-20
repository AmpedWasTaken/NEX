const STEPS: u64 = 500_000_000;

fn main() {
    let mut x: u64 = 88172645463325252;
    let mut acc: u64 = 0;
    for _ in 0..STEPS {
        x ^= x << 13;
        x ^= x >> 7;
        x ^= x << 17;
        acc ^= x >> 11;
    }
    println!("{}", x);
    println!("{}", acc);
}
