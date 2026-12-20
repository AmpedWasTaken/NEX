const LIMIT: u32 = 2_000_000;

fn is_prime(n: u32) -> bool {
    if n % 2 == 0 {
        return n == 2;
    }
    let mut d: u32 = 3;
    while d * d <= n {
        if n % d == 0 {
            return false;
        }
        d += 2;
    }
    n > 1
}

fn main() {
    let mut count: u32 = 0;
    for n in 2..LIMIT {
        if is_prime(n) {
            count += 1;
        }
    }
    println!("{}", count);
}
