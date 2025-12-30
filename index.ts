import { cpus } from 'os'
import { spawn } from 'bun'

const workers = cpus().length

console.log(`🚀 Starting ${workers} KV workers`)

for (let i = 0; i < workers; i++) {
  spawn({
    cmd: ['bun', 'run', 'worker.ts'],
    env: {
      ...process.env,
      WORKER_ID: String(i)
    }
  })
}
