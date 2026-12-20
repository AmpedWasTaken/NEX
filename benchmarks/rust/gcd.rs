const N: u32 = 3000;

fn gcd(mut a: u32, mut b: u32) -> u32 {
    while b != 0 {
        let t = b;
        b = a % b;
        a = t;
    }
    a
}

fn main() {
    let mut sum: u64 = 0;
    for i in 1..=N {
        for j in 1..=N {
            sum += gcd(i, j) as u64;
        }
    }
    println!("{}", sum);
}
