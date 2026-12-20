const N = 3000;

function gcd(a, b) {
    while (b !== 0) {
        const t = b;
        b = a % b;
        a = t;
    }
    return a;
}

let sum = 0;
for (let i = 1; i <= N; i++) {
    for (let j = 1; j <= N; j++) {
        sum += gcd(i, j);
    }
}
console.log(sum);
