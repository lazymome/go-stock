// Standalone validation only. This file is never imported by the application.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { getPlatformSupport, probe, run } from '@microsoft/mxc-sdk/v1';

const here = path.dirname(fileURLToPath(import.meta.url));
const project = path.resolve(here, '../..');
const output = path.join(project, 'outputs/mxc-validation');
const pythonRoot = path.join(output, 'runtime/python');
const fixtures = path.join(output, 'fixtures');
for (const name of ['input', 'workspace', 'temp', 'outside', 'programs']) {
  fs.mkdirSync(path.join(fixtures, name), { recursive: true });
}
fs.writeFileSync(path.join(fixtures, 'input/data.csv'), 'price\n10\n20\n');
fs.writeFileSync(path.join(fixtures, 'outside/sentinel.txt'), 'synthetic-host-data');
const hello = path.join(fixtures, 'programs/hello.py');
fs.writeFileSync(hello, 'import json,sys,os\n' + (process.argv.includes('--ctypes') ? 'import ctypes\n' : '') + 'print(json.dumps({"python":sys.version,"cwd":os.getcwd()}))\n');
const windows = process.env.SystemRoot;
const request = {
  containment: { type: 'processcontainer' },
  command: `"${path.join(pythonRoot, 'python.exe')}" -I "${hello}"`,
  workingDirectory: path.join(fixtures, 'workspace'),
  filesystem: {
    deniedPaths: ['C:\\', 'D:\\'],
    readonlyPaths: [pythonRoot, path.join(fixtures, 'programs'), path.join(fixtures, 'input'), path.join(windows, 'System32'), path.join(windows, 'Fonts'), path.join(windows, 'WinSxS'), path.join(windows, 'Globalization')],
    readwritePaths: [path.join(fixtures, 'workspace'), path.join(fixtures, 'temp')],
  },
  network: { egress: { default: 'deny' }, ingress: { default: 'deny', hostLoopback: 'deny' } },
  ui: { disable: true, clipboard: 'none', allowInputInjection: false },
  environment: {
    SystemRoot: windows, WINDIR: windows,
    PATH: `${pythonRoot};${path.join(windows, 'System32')}`,
    TEMP: path.join(fixtures, 'temp'), TMP: path.join(fixtures, 'temp'),
    HOME: path.join(fixtures, 'workspace'), USERPROFILE: path.join(fixtures, 'workspace'),
    LOCALAPPDATA: path.join(fixtures, 'temp'), APPDATA: path.join(fixtures, 'temp'),
    MPLCONFIGDIR: path.join(fixtures, 'temp/matplotlib'),
    OPENBLAS_NUM_THREADS: '2', OMP_NUM_THREADS: '2',
  },
  inheritDefaultEnvironment: false,
  timeoutMs: 10000,
};
const report = { timestamp: new Date().toISOString(), sdkVersion: '1.1.0', node: process.version, request };
if (process.argv.includes('--ui-compatible')) {
  request.ui.disable = false;
  request.containment.config = { ui: { isolation: 'container', desktopSystemControl: false, systemSettings: 'none', ime: false } };
}
if (process.argv.includes('--capture')) request.containment.config = { ...request.containment.config, captureDenials: { mode: 'block', outputPath: path.join(output, 'denials.json') } };
try {
  report.platform = getPlatformSupport();
  report.probe = probe(request);
  if (report.probe.error || report.probe.tier !== 'base-container') throw new Error('Required native policy is unavailable');
  report.hello = await run(request, { telemetry: { enabled: false } });
  report.passed = report.hello.exitCode === 0 && !report.hello.timedOut && report.hello.stdout.includes('python');
} catch (error) {
  report.error = { code: error.code, message: error.message, nativeCode: error.nativeCode, details: error.details };
  report.passed = false;
}
fs.writeFileSync(path.join(output, process.argv.includes('--ui-compatible') ? 'probe-ui-compatible.json' : 'probe.json'), JSON.stringify(report, null, 2));
console.log(JSON.stringify(report, null, 2));
process.exitCode = report.passed ? 0 : 1;
