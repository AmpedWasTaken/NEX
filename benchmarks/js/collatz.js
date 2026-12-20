const LIMIT = 3000000;
let best = 0, bestSteps = 0;
for (let start = 1; start < LIMIT; start++) {
    let n = start, steps = 0;
    while (n !== 1) {
        if (n % 2 === 0) n = n / 2;
        else n = 3 * n + 1;
        steps += 1;
    }
    if (steps > bestSteps) {
        best = start;
        bestSteps = steps;
    }
}
console.log(best);
console.log(bestSteps);
