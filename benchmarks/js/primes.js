const LIMIT = 2000000;

function isPrime(n) {
    if (n % 2 === 0) return n === 2;
    for (let d = 3; d * d <= n; d += 2) {
        if (n % d === 0) return false;
    }
    return n > 1;
}

let count = 0;
for (let n = 2; n < LIMIT; n++) {
    if (isPrime(n)) count += 1;
}
console.log(count);
