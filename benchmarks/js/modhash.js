const STEPS = 300000000, MOD = 1000000007;
let h = 0;
for (let i = 0; i < STEPS; i++) {
    h = (h * 31 + i) % MOD;
}
console.log(h);
