const TERMS = 400000000;
let sum = 0.0, sign = 1.0;
for (let k = 0; k < TERMS; k++) {
    sum += sign / (2.0 * k + 1.0);
    sign = -sign;
}
console.log(Math.trunc(sum * 4.0 * 1000000000000.0));
