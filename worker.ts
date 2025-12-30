import { Elysia } from 'elysia'

type ValueEntry = {
  value: any
  expiresAt?: number
}

const store = new Map<string, ValueEntry>()
const workerId = process.env.WORKER_ID

const app = new Elysia()

app.post('/set/:key', ({ params, body }) => {
  const { value, ttl } = body as { value: any; ttl?: number }

  store.set(params.key, {
    value,
    expiresAt: ttl ? Date.now() + ttl * 1000 : undefined
  })

  return { ok: true, worker: workerId }
})

app.get('/get/:key', ({ params }) => {
  const entry = store.get(params.key)
  if (!entry) return { error: 'not found' }

  if (entry.expiresAt && Date.now() > entry.expiresAt) {
    store.delete(params.key)
    return { error: 'expired' }
  }

  return { value: entry.value, worker: workerId }
})

app.delete('/delete/:key', ({ params }) => {
  return { deleted: store.delete(params.key) }
})

setInterval(() => {
  const now = Date.now()
  for (const [k, v] of store) {
    if (v.expiresAt && now > v.expiresAt) {
      store.delete(k)
    }
  }
}, 10_000)

app.listen(3000)

console.log(`⚙️ Worker ${workerId} listening on :3000`)
