const LINES = 3000000, MOD = 1000000007;
let h = 0;
let chunk = [];
for (let i = 0; i < LINES; i++) {
    h = (h * 31 + i) % MOD;
    chunk.push(h);
    if (chunk.length === 65536) {
        process.stdout.write(chunk.join("\n") + "\n");
        chunk = [];
    }
}
if (chunk.length > 0) process.stdout.write(chunk.join("\n") + "\n");
