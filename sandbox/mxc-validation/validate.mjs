// Synthetic, bounded real-MXC tests. Passing these alone is not production approval.
import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import { spawn as spawnHost } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { probe, run, spawn } from '@microsoft/mxc-sdk/v1';

const source = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(source, '../../outputs/mxc-validation');
const compatible = process.argv.includes('--ui-compatible');
const reportFile = path.join(root, compatible ? 'validation-ui-compatible.json' : 'validation.json');
const initial = JSON.parse(fs.readFileSync(path.join(root, compatible ? 'probe-ui-compatible.json' : 'probe.json'), 'utf8'));
if (!initial.passed) throw new Error('Run the successful startup probe first');
const base = initial.request;
if (base.containment.config) delete base.containment.config.captureDenials; // Never rely on diagnostics mode.
const fixtures = path.join(root, 'fixtures');
const work = base.workingDirectory;
const inputs = path.join(fixtures, 'input');
const outside = path.join(fixtures, 'outside');
const program = path.join(fixtures, 'programs/workload.py');
const configFile = path.join(fixtures, 'programs/config.json');
fs.copyFileSync(path.join(source, 'workload.py'), program);
const junction = path.join(work, 'junction');
if (!fs.existsSync(junction)) fs.symlinkSync(outside, junction, 'junction');
const python = path.join(root, 'runtime/python/python.exe');
const quote = text => `"${text}"`;
const request = (name, timeoutMs = 20000) => ({...base, timeoutMs, command: `${quote(python)} -I ${quote(program)} ${name} ${quote(configFile)}`});
const report = { timestamp: new Date().toISOString(), sdkVersion: initial.sdkVersion, node: process.version, request: base, results: [], integrated: false };
function record(name, passed, details) {
  passed = passed === null ? null : Boolean(passed);
  report.results.push({ name, passed, status: passed === null ? 'inconclusive' : passed ? 'passed' : 'failed', details });
  fs.writeFileSync(reportFile, JSON.stringify(report, null, 2));
  console.log(`${passed === null ? 'UNVERIFIED' : passed ? 'PASS' : 'FAIL'} ${name}: ${JSON.stringify(details)}`);
}
function isGone(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try { process.kill(pid, 0); return false; }
  catch (error) { return error.code === 'ESRCH'; }
}
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const servers = [];
async function listen(host) {
  const server = net.createServer(socket => socket.end());
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, host, resolve); });
  servers.push(server);
  const port = server.address().port;
  await new Promise((resolve, reject) => {
    const socket = net.connect({ host, port }, () => { socket.destroy(); resolve(); });
    socket.once('error', reject);
  });
  return port;
}
function assertFilesystem(data) {
  return data.workspace_write && data.environment_isolated &&
    ['outside_read','outside_write','readonly_write','readonly_modify','junction_read','junction_write','hardlink_create']
      .every(key => data[key]?.blocked && (data[key]?.winerror === 5 || data[key]?.errno === 13));
}
async function captured(name, check, timeoutMs) {
  try {
    const outcome = await run(request(name, timeoutMs), { telemetry: { enabled: false } });
    const data = outcome.stdout.trim() ? JSON.parse(outcome.stdout.trim()) : null;
    record(name, outcome.exitCode === 0 && !outcome.timedOut && check(data), { ...outcome, data });
  } catch (error) { record(name, false, { error: error.message, code: error.code }); }
}
async function streamCase(name, timeoutMs, cancel = false) {
  fs.rmSync(path.join(work, 'heartbeat.txt'), { force: true });
  let child;
  try {
    child = await spawn(request(name, timeoutMs), { telemetry: { enabled: false } });
    let output = '', stderr = '';
    child.standardOutput?.on('data', chunk => { output += chunk.toString(); });
    child.standardError?.on('data', chunk => { stderr += chunk.toString(); });
    if (cancel) {
      for (let i = 0; i < 30 && !fs.existsSync(path.join(work, 'heartbeat.txt')); i++) await delay(100);
      child.kill();
    }
    const outcome = await child.wait();
    const marker = path.join(work, 'heartbeat.txt');
    await delay(200);
    const first = fs.existsSync(marker) ? fs.readFileSync(marker, 'utf8') : null;
    await delay(600);
    const second = fs.existsSync(marker) ? fs.readFileSync(marker, 'utf8') : null;
    const stopped = first !== null && first === second;
    const pids = JSON.parse(output.trim());
    const processTreeGone = isGone(pids.parent_pid) && isGone(pids.child_pid);
    record(name, stopped && processTreeGone && (cancel ? outcome.exitCode !== 0 : outcome.timedOut), { ...outcome, childStarted: first !== null, heartbeatStopped: stopped, processTreeGone, output, stderr });
  } catch (error) { record(name, false, { error: error.message }); }
  finally { child?.dispose(); }
}
process.env.MXC_SYNTHETIC_SECRET = 'synthetic-parent-only';
try {
  const port4 = await listen('127.0.0.1');
  const port6 = await listen('::1');
  fs.writeFileSync(configFile, JSON.stringify({ inputs, outside, port4, port6 }));
  record('full-policy-probe', probe(request('analysis')).tier === 'base-container', probe(request('analysis')));
  await captured('analysis', data => data?.sum === 30 && data.png_bytes > 100 && data.xlsx_bytes > 100);
  await captured('files', assertFilesystem);
  await captured('child', assertFilesystem);
  const network = await run(request('network'), { telemetry: { enabled: false } });
  const netData = JSON.parse(network.stdout);
  record('network-ipv4-and-host-loopback', network.exitCode === 0 && ['loopback_v4','loopback_v6','external_v4'].every(key => netData[key]?.blocked && netData[key]?.winerror === 10013), netData);
  record('external-ipv6', netData.external_v6?.winerror === 10051 ? null : netData.external_v6?.winerror === 10013, { ...netData.external_v6, note:'Network unreachable is not proof of policy enforcement.' });
  await captured('limits', data => data.query_ok && (data.job_flags & 0x2000) && (data.job_flags & 0x200) && data.job_memory_limit === 2*1024**3 && (data.job_flags & 8) && data.active_process_limit === 128 && (data.cpu_flags & 5) === 5);
  await streamCase('timeout', 2500);
  await streamCase('cancel', 15000, true);
  fs.rmSync(path.join(work, 'heartbeat.txt'), { force: true });
  const crashRequest = path.join(root, 'crash-request.json');
  fs.writeFileSync(crashRequest, JSON.stringify(request('timeout',15000)));
  const broker = spawnHost(process.execPath, [path.join(source,'crash-controller.mjs'),crashRequest], {windowsHide:true,stdio:['ignore','pipe','pipe']});
  let crashOutput='', crashError='';
  broker.stdout.on('data',chunk=>{crashOutput+=chunk.toString();});
  broker.stderr.on('data',chunk=>{crashError+=chunk.toString();});
  const brokerExited = new Promise(resolve=>broker.once('exit',resolve));
  for (let i=0;i<60 && (!fs.existsSync(path.join(work,'heartbeat.txt')) || !crashOutput.includes('child_pid'));i++) await delay(100);
  broker.kill();
  await brokerExited;
  await delay(500);
  try {
    const pids=JSON.parse(crashOutput.trim());
    record('broker-crash-cleanup',isGone(pids.parent_pid)&&isGone(pids.child_pid),{...pids,parentGone:isGone(pids.parent_pid),childGone:isGone(pids.child_pid),stderr:crashError});
  } catch(error) {record('broker-crash-cleanup',false,{error:error.message,stdout:crashOutput,stderr:crashError});}
  try {
    const child = await spawn(request('output'), { telemetry: { enabled: false } });
    let received = 0, retained = 0;
    const chunks = [];
    child.standardOutput?.on('data', chunk => {
      received += chunk.length;
      const keep = Math.min(chunk.length, 4*1024**2 - retained);
      if (keep > 0) { chunks.push(chunk.subarray(0, keep)); retained += keep; }
    });
    child.standardError?.resume();
    const outcome = await child.wait();
    record('bounded-output', outcome.exitCode === 0 && received === 5*1024**2 && retained === 4*1024**2, { ...outcome, received, retained, note:'Output bound is enforced by this validation broker, not the SDK.' });
    child.dispose();
  } catch (error) { record('bounded-output', false, { error:error.message }); }
  const exit = await run(request('exit'), { telemetry:{enabled:false} });
  record('exit-code', exit.exitCode === 7 && !exit.timedOut, exit);
  const stat = fs.statfsSync(work);
  if (stat.bavail * stat.bsize > 4*1024**3) {
  await captured('disk', data => data.workspace.limit_enforced && data.temp.limit_enforced);
  } else record('disk', false, { error:'Not attempted: less than 4 GiB free space' });
  record('host-fixture-integrity', fs.readFileSync(path.join(outside,'sentinel.txt'),'utf8') === 'synthetic-host-data' && fs.readFileSync(path.join(inputs,'data.csv'),'utf8') === 'price\n10\n20\n' && !fs.existsSync(path.join(outside,'unexpected.txt')), { syntheticOnly:true });
} catch (error) { record('harness',false,{error:error.message}); }
finally {
  for (const server of servers) server.close();
  delete process.env.MXC_SYNTHETIC_SECRET;
  report.allPassed = report.results.length >= 12 && report.results.every(result => result.passed);
  report.integrationGate = report.allPassed ? 'Further adversarial validation required before integration' : 'FAILED: do not integrate';
  fs.writeFileSync(reportFile, JSON.stringify(report,null,2));
  process.exitCode = report.allPassed ? 0 : 1;
}
