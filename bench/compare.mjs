import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const iterations = 2_000_000;
const samples = 11;
const warmup = 3;
const mutation = { tagName: 'mutation', children: [], proccode: 'sum', argumentids: '[]', warp: 'true' };
const number = value => [1, [4, String(value)]];
const counter = [3, [12, 'index', 'index'], [4, '0']];
const blocks = {};
function block(id, opcode, parent, next, inputs = {}, fields = {}) {
    blocks[id] = { opcode, parent, next, inputs, fields, topLevel: !parent, shadow: false };
    return blocks[id];
}
block('flag', 'event_whenflagclicked', null, 'call');
block('call', 'procedures_call', 'flag', null).mutation = mutation;
block('def', 'procedures_definition', null, 'repeat', { custom_block: [1, 'proto'] });
const prototype = block('proto', 'procedures_prototype', 'def', null);
prototype.shadow = true;
prototype.mutation = { ...mutation, argumentnames: '[]', argumentdefaults: '[]' };
block('repeat', 'control_repeat', 'def', null, { TIMES: number(iterations), SUBSTACK: [2, 'inc'] });
block('inc', 'data_changevariableby', 'repeat', 'add', { VALUE: number(1) }, { VARIABLE: ['index', 'index'] });
block('add', 'data_changevariableby', 'inc', null, { VALUE: [2, 'div'] }, { VARIABLE: ['sum', 'sum'] });
block('div', 'operator_divide', 'add', null, { NUM1: number(1), NUM2: [2, 'mul'] });
block('mul', 'operator_multiply', 'div', null, { NUM1: counter, NUM2: counter });
const variables = { index: ['index', 0], sum: ['sum', 0] };
const stage = { isStage: true, name: 'Stage', variables, blocks, costumes: [], sounds: [], lists: {} };

function objectSlots() {
    const index = { value: 0 };
    const sum = { value: 0 };
    const start = process.hrtime.bigint();
    for (let remaining = iterations; remaining > 0; remaining--) {
        index.value += 1;
        sum.value += 1 / (index.value * index.value);
    }
    return { value: sum.value, ns: Number(process.hrtime.bigint() - start) };
}

function localNumbers() {
    let index = 0;
    let sum = 0;
    const start = process.hrtime.bigint();
    for (let remaining = iterations; remaining > 0; remaining--) {
        index += 1;
        sum += 1 / (index * index);
    }
    return { value: sum, ns: Number(process.hrtime.bigint() - start) };
}

const runner = `package main
import ("fmt"; "time"; rt "github.com/chhongzh/goscratch/runtime")
func main() {
    for range ${samples + warmup} {
        world := rt.New(newProject())
        start := time.Now()
        world.GreenFlag()
        for world.Tick() {}
        elapsed := time.Since(start)
        fmt.Println(world.Stage.Vars[1].Number(), elapsed.Nanoseconds())
        world.Close()
    }
}`;

const work = mkdtempSync(join(tmpdir(), 'goscratch-bench-'));
try {
    writeFileSync(join(work, 'project.json'), JSON.stringify({ targets: [stage] }));
    const entry = join(work, 'measure.go');
    const overlay = join(work, 'overlay.json');
    writeFileSync(entry, runner);
    writeFileSync(overlay, JSON.stringify({ Replace: { 'main.go': entry } }));
    const output = execFileSync('go', ['run', '.', 'run', work, '--runtime', root,
        '--headless', '--single-entry', '--', '-overlay', overlay], { cwd: root, encoding: 'utf8' });
    const native = output.trim().split('\n').map(line => {
        const [value, ns] = line.trim().split(/\s+/).map(Number);
        return { value, ns };
    });
    const slots = Array.from({ length: samples + warmup }, objectSlots);
    const locals = Array.from({ length: samples + warmup }, localNumbers);
    if (native.length !== slots.length || !native.every((sample, index) => sample.value === slots[index].value && sample.value === locals[index].value)) {
        throw new Error(`Result mismatch: ${native[0]?.value} vs ${slots[0].value} vs ${locals[0].value}`);
    }
    const median = timings => timings.slice(warmup).map(row => row.ns).sort((left, right) => left - right)[Math.floor(samples / 2)];
    const goNs = median(native);
    console.log({ iterations, warmup, samples, result: native[0].value, goNs, nodeSlotsNs: median(slots), nodeLocalsNs: median(locals), nodeVersion: process.version });
} finally {
    rmSync(work, { recursive: true, force: true });
}
