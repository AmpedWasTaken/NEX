const SIZE: i64 = 1200;
const MAX_ITER: i64 = 500;

fn main() {
    let size = SIZE as f64;
    let mut inside: i64 = 0;
    let mut total: i64 = 0;
    for py in 0..SIZE {
        let ci = py as f64 * 2.5 / size - 1.25;
        for px in 0..SIZE {
            let cr = px as f64 * 2.5 / size - 2.0;
            let mut zr = 0.0f64;
            let mut zi = 0.0f64;
            let mut i: i64 = 0;
            while i < MAX_ITER && zr * zr + zi * zi <= 4.0 {
                let t = zr * zr - zi * zi + cr;
                zi = 2.0 * zr * zi + ci;
                zr = t;
                i += 1;
            }
            total += i;
            if i == MAX_ITER {
                inside += 1;
            }
        }
    }
    println!("{}", inside);
    println!("{}", total);
}
