const TERMS: i64 = 400_000_000;

fn main() {
    let mut sum = 0.0f64;
    let mut sign = 1.0f64;
    for k in 0..TERMS {
        sum += sign / (2.0 * k as f64 + 1.0);
        sign = -sign;
    }
    println!("{}", (sum * 4.0 * 1000000000000.0) as i64);
}
