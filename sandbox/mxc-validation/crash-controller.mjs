// The validator terminates this broker to test OS cleanup of its own synthetic workload.
import fs from 'node:fs';
import { spawn } from '@microsoft/mxc-sdk/v1';
const request = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const processHandle = await spawn(request, { telemetry: { enabled: false } });
processHandle.standardOutput?.pipe(process.stdout);
processHandle.standardError?.pipe(process.stderr);
await processHandle.wait();
processHandle.dispose();
