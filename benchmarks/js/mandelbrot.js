const SIZE = 1200, MAX_ITER = 500;
const size = SIZE;
let inside = 0, total = 0;
for (let py = 0; py < SIZE; py++) {
    const ci = py * 2.5 / size - 1.25;
    for (let px = 0; px < SIZE; px++) {
        const cr = px * 2.5 / size - 2.0;
        let zr = 0.0, zi = 0.0, i = 0;
        while (i < MAX_ITER && zr * zr + zi * zi <= 4.0) {
            const t = zr * zr - zi * zi + cr;
            zi = 2.0 * zr * zi + ci;
            zr = t;
            i += 1;
        }
        total += i;
        if (i === MAX_ITER) inside += 1;
    }
}
console.log(inside);
console.log(total);
