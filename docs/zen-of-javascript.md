# The Zen of JavaScript Coding

> Inspired by [Go the right way](https://bitfieldconsulting.com/posts/go-right-way) (Bitfield Consulting)

A practical, opinionated set of principles for writing clean, reliable, idiomatic JavaScript - both in Node.js and the browser.

---

## 0. Setup: Use the Svelte Language AI Coding Tools 

https://svelte.dev/docs/ai/overview


## 1. Build modules, not monoliths

Good JavaScript is a constellation of small, composable modules. Your entry point should do almost nothing: load config, wire dependencies, call your core logic.

**Guidelines:**

- Keep modules small and focused
- Export a clean public API; hide internal helpers
- Separate I/O from logic
- Prefer flat directory structures

**Example:**

```javascript
// user-service.js
export async function getUser(id, db) {
    return db.query('SELECT * FROM users WHERE id = ?', [id]);
}

// index.js (entry point)
import { getUser } from './user-service.js';
import { db } from './db.js';

async function main() {
    const id = process.argv[2];
    const user = await getUser(id, db);
    console.log(user);
}

main();
```

---

## 2. Test everything (and enjoy it)

Tests are a design tool, not a chore. If something is hard to test, the design is wrong.

**Guidelines:**

- Test through the public API, not internals
- Keep tests small and readable
- Use Vitest for speed and clarity
- Avoid mocking unless necessary

**Example (Vitest):**

```javascript
// sum.js
export function sum(a, b) {
    return a + b;
}

// sum.test.js
import { describe, test, expect } from 'vitest';
import { sum } from './sum.js';

describe('sum', () => {
    test('adds two numbers', () => {
        expect(sum(2, 3)).toBe(5);
    });
});
```

---

## 3. Write code for reading

Readable code is better than clever code. JavaScript's flexibility makes clarity essential.

**Guidelines:**

- Prefer descriptive names
- Keep functions at one level of abstraction
- Extract "paperwork" into helpers
- Comment *why*, not *what*

**Example (prefer descriptive names):**

```javascript
// Bad
function h(u) {
    return u.map(x => x * 2);
}

// Good
function doubleValues(values) {
    return values.map(v => v * 2);
}
```

**Example (keep functions at one level of abstraction):**

```javascript
// Bad - mixes high-level flow with low-level details
async function processOrder(order) {
    const tax = order.items.reduce((sum, item) => sum + item.price * 0.08, 0);
    const total = order.items.reduce((sum, item) => sum + item.price, 0) + tax;
    const response = await fetch('/api/orders', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...order, total })
    });
    if (!response.ok) throw new Error('Failed to submit order');
    return response.json();
}

// Good - each function operates at a single level
async function processOrder(order) {
    const total = calculateTotal(order.items);
    return submitOrder({ ...order, total });
}

function calculateTotal(items) {
    const subtotal = items.reduce((sum, item) => sum + item.price, 0);
    const tax = subtotal * 0.08;
    return subtotal + tax;
}

async function submitOrder(order) {
    const response = await fetch('/api/orders', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(order)
    });
    if (!response.ok) throw new Error('Failed to submit order');
    return response.json();
}
```

**Example (extract paperwork into helpers):**

```javascript
// Bad - validation "paperwork" clutters the main logic
function createEvent(name, startDate, endDate) {
    if (typeof name !== 'string' || name.trim() === '') {
        throw new Error('Event name must be a non-empty string');
    }
    if (!(startDate instanceof Date) || isNaN(startDate)) {
        throw new Error('Start date must be a valid Date');
    }
    if (!(endDate instanceof Date) || isNaN(endDate)) {
        throw new Error('End date must be a valid Date');
    }
    if (endDate <= startDate) {
        throw new Error('End date must be after start date');
    }
    return { name: name.trim(), startDate, endDate };
}

// Good - validation extracted to helpers
function requireNonEmptyString(value, fieldName) {
    if (typeof value !== 'string' || value.trim() === '') {
        throw new Error(`${fieldName} must be a non-empty string`);
    }
    return value.trim();
}

function requireValidDate(value, fieldName) {
    if (!(value instanceof Date) || isNaN(value)) {
        throw new Error(`${fieldName} must be a valid Date`);
    }
    return value;
}

function createEvent(name, startDate, endDate) {
    const validName = requireNonEmptyString(name, 'Event name');
    const validStart = requireValidDate(startDate, 'Start date');
    const validEnd = requireValidDate(endDate, 'End date');

    if (validEnd <= validStart) {
        throw new Error('End date must be after start date');
    }

    return { name: validName, startDate: validStart, endDate: validEnd };
}
```

---

## 4. Make invalid states impossible

Design your APIs so misuse is difficult or impossible.

**Guidelines:**

- Use factory functions to enforce invariants
- Validate early and fail fast
- Avoid objects with many optional fields
- Prefer explicit parameters

**Example (factory functions to enforce invariants):**

```javascript
// Bad - plain object allows invalid states
const account = {
    balance: 100,
    status: 'active'
};
account.balance = -500;  // Nothing prevents negative balance
account.status = 'banana';  // Nothing prevents invalid status

// Good - factory function enforces invariants
function createAccount(initialBalance) {
    if (initialBalance < 0) {
        throw new Error('Initial balance cannot be negative');
    }

    // can only be read/modified through the returned methods
    let balance = initialBalance;
    let status = 'active';

    return {
        getBalance() {
            return balance;
        },

        deposit(amount) {
            if (amount <= 0) {
                throw new Error('Deposit amount must be positive');
            }
            balance += amount;
        },

        withdraw(amount) {
            if (amount <= 0) {
                throw new Error('Withdrawal amount must be positive');
            }
            if (amount > balance) {
                throw new Error('Insufficient funds');
            }
            balance -= amount;
        },

        close() {
            if (balance !== 0) {
                throw new Error('Cannot close account with non-zero balance');
            }
            status = 'closed';
        },

        getStatus() {
            return status;
        }
    };
}

const account = createAccount(100);
account.deposit(50);      // balance: 150
account.withdraw(30);     // balance: 120
// account.withdraw(200); // Error: Insufficient funds
// account.close();       // Error: Cannot close account with non-zero balance
```

**Example (validate early and fail fast):**

```javascript
function createUser({ name, email }) {
    if (!name || !email) {
        throw new Error('User must have name and email');
    }
    return { name, email };
}

const user = createUser({ name: 'Alice', email: 'a@example.com' });
```

---

## 5. Wrap errors, don't flatten them

Modern JavaScript (since ECMAScript 2022) supports error causes - use them. Preserve the original error while adding context.

**Guidelines:**

- Use `new Error(message, { cause })`
- Create custom error classes for sentinel cases
- Never match errors by string

**Example:**

```javascript
import fs from 'node:fs/promises';

export async function loadConfig(path) {
    try {
        const text = await fs.readFile(path, 'utf8');
        return JSON.parse(text);
    } catch (err) {
        throw new Error(`Failed to load config from ${path}`, { cause: err });
    }
}
```

---

## 6. Avoid mutable global state

Globals are invisible dependencies. They make testing harder and bugs sneakier.

**Guidelines:**

- Avoid module-level mutable variables
- Prefer dependency injection
- Don't mutate `global`, `process`, or built-ins
- Avoid singletons unless stateless

**Example:**

```javascript
// Instead of:
let counter = 0;
export function nextId() {
    return counter++;
}

// Prefer:
export function createIdGenerator() {
    let counter = 0;
    return () => {
        counter += 1;
        return `id-${counter}`;
    };
}
```

---

## 7. Use concurrency sparingly - and always with async/await inside try/catch

Async code is powerful but easy to misuse. The safest default is simple: use `async/await` and wrap every awaited operation in `try/catch`.

**Guidelines:**

- Prefer `async/await` over raw Promises
- Wrap awaited operations in `try/catch`
- Avoid "fire-and-forget" Promises
- Use `Promise.all` only for independent tasks
- Use `AbortController` for cancellation

**Example:**

```javascript
async function fetchUser(id, api) {
    try {
        const user = await api.getUser(id);
        return user;
    } catch (err) {
        throw new Error(`Failed to fetch user ${id}`, { cause: err });
    }
}

async function fetchAll(ids, api) {
    try {
        return await Promise.all(ids.map(id => fetchUser(id, api)));
    } catch (err) {
        console.error('One of the fetches failed', err);
        throw err;
    }
}
```

**Example (AbortController for cancellation):**

```javascript
async function fetchWithTimeout(url, timeoutMs = 5000) {
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), timeoutMs);

    try {
        const response = await fetch(url, { signal: controller.signal });
        return await response.json();
    } catch (err) {
        if (err.name === 'AbortError') {
            throw new Error(`Request to ${url} timed out after ${timeoutMs}ms`);
        }
        throw err;
    } finally {
        clearTimeout(timeoutId);
    }
}

// Manual cancellation - the caller decides when to abort
async function loadData(url, signal) {
    const response = await fetch(url, { signal });
    return response.json();
}

// In a component or event handler
const controller = new AbortController();

try {
    const data = await loadData('/api/data', controller.signal);
} catch (err) {
    if (err.name !== 'AbortError') throw err;
}

// Later, if the user navigates away or clicks cancel:
controller.abort();
```

---

## 8. Decouple code from the environment

Modules shouldn't know about environment variables, CLI args, or global browser state.

**Guidelines:**

- Read `process.env` only in the entry point
- Pass configuration explicitly
- Avoid filesystem assumptions in shared modules
- Prefer bundling assets over runtime file reads

**Example:**

```javascript
// config.js
export function createConfig(env) {
    return {
        port: Number(env.PORT ?? 3000),
        dbUrl: env.DB_URL,
    };
}

// index.js
import { createConfig } from './config.js';

async function main() {
    const config = createConfig(process.env);
    console.log(config);
}

main();
```

---

## 9. Design for errors

JavaScript's error culture is inconsistent - fix that in your own code.

**Guidelines:**

- Never ignore rejected promises
- Provide helpful error messages
- Retry transient failures when appropriate
- Don't use exceptions for control flow

**Example:**

```javascript
export async function safeJsonParse(text) {
    try {
        return JSON.parse(text);
    } catch {
        return null; // predictable fallback
    }
}
```

---

## 10. Log only actionable information

Logs should help someone fix a problem - not drown them in noise.

**Guidelines:**

- Log only what's actionable
- Use structured logs (JSON) in production
- Never log secrets
- Use tracing for request-scoped debugging

**Example:**

```javascript
export function logError(err, context = {}) {
    console.error(JSON.stringify({
        level: 'error',
        message: err.message,
        context,
        timestamp: new Date().toISOString(),
    }));
}
```

---

## 11. Use Dependency Injection to keep code pure, testable, and extensible

Dependency Injection (DI) keeps modules clean, predictable, and easy to test. Instead of creating dependencies inside your module, accept them as parameters.

**Guidelines:**

- Never create dependencies inside your module - accept them as parameters
- Prefer factory functions (`createX`) to construct services
- Inject everything that varies: storage, ID generators, clocks, HTTP clients
- Keep modules pure and free of global state

### Example: A Task Service Built with Dependency Injection

**1. The service module:**

```javascript
// task-service.js
export function createTaskService({ generateId, storage }) {
    return {
        async createTask(title) {
            if (!title) {
                throw new Error('Task must have a title');
            }

            const id = generateId();
            const task = { id, title, done: false };

            await storage.save(task);
            return task;
        },

        async getTask(id) {
            return storage.load(id);
        },

        async markDone(id) {
            const task = await storage.load(id);
            if (!task) {
                throw new Error(`Task ${id} not found`);
            }

            const updated = { ...task, done: true };
            await storage.save(updated);
            return updated;
        },

        async listTasks() {
            return storage.list();
        }
    };
}
```

**2. ID generator dependency:**

```javascript
// createIdGenerator.js
export function createIdGenerator() {
    let counter = 0;
    return () => {
        counter += 1;
        return `task-${counter}`;
    };
}

// Usage:
const generateId = createIdGenerator();
console.log(generateId()); // 'task-1'
console.log(generateId()); // 'task-2'
console.log(generateId()); // 'task-3'

// Each call to createIdGenerator() creates an independent counter:
const generateIdA = createIdGenerator();
const generateIdB = createIdGenerator();
console.log(generateIdA()); // 'task-1'
console.log(generateIdB()); // 'task-1' (separate counter)
console.log(generateIdA()); // 'task-2'
```

**3. In-memory storage dependency:**

```javascript
// memory-storage.js
export function createMemoryStorage() {
    const store = new Map();

    return {
        async save(task) {
            store.set(task.id, task);
        },

        async load(id) {
            return store.get(id) ?? null;
        },

        async list() {
            return Array.from(store.values());
        }
    };
}
```

**4. User code wiring everything together:**

```javascript
// index.js
import { createIdGenerator } from './createIdGenerator.js';
import { createMemoryStorage } from './memory-storage.js';
import { createTaskService } from './task-service.js';

async function main() {
    const generateId = createIdGenerator();
    const storage = createMemoryStorage();

    const tasks = createTaskService({ generateId, storage });

    const t1 = await tasks.createTask('Write documentation');
    const t2 = await tasks.createTask('Review pull requests');

    console.log(await tasks.getTask(t1.id));
    console.log(await tasks.markDone(t2.id));
    console.log(await tasks.listTasks());
}

main();
```

**5. Testing with Vitest becomes trivial:**

```javascript
// task-service.test.js
import { describe, test, expect } from 'vitest';
import { createTaskService } from './task-service.js';

function createFakeStorage() {
    const store = new Map();
    return {
        async save(task) { store.set(task.id, task); },
        async load(id) { return store.get(id) ?? null; },
        async list() { return Array.from(store.values()); }
    };
}

describe('task service', () => {
    test('creates a task', async () => {
        const generateId = () => 'id-1';
        const storage = createFakeStorage();

        const tasks = createTaskService({ generateId, storage });

        const task = await tasks.createTask('Test');
        expect(task).toEqual({ id: 'id-1', title: 'Test', done: false });
    });
});
```

No mocks. No globals. No setup pain.

---

## 12. Use the Fluent Interface Pattern

A fluent interface makes configuration read like a sentence. When each method returns the same object, callers can chain setup steps without burying options in a giant argument list or a fragile configuration object.

**Guidelines:**

- Return `this` from mutation methods
- Keep each method focused on a single change
- Use fluent APIs for configuration and assembly, not for business logic

**Example:**

```javascript
class QueryBuilder {
    constructor() {
        this.filters = [];
        this.limit = 10;
        this.order = 'created_at';
    }

    where(expr) {
        this.filters.push(expr);
        return this;
    }

    limit(n) {
        this.limit = n;
        return this;
    }

    orderBy(column) {
        this.order = column;
        return this;
    }

    build() {
        return {
            filters: this.filters,
            limit: this.limit,
            order: this.order,
        };
    }
}

const query = new QueryBuilder()
    .where('active = true')
    .orderBy('created_at')
    .limit(10)
    .build();
```

This keeps setup readable and makes the intent obvious at the call site.

---

## Summary

| # | Principle |
| --- | ----------- |
| 1 | Build modules, not monoliths |
| 2 | Test everything (and enjoy it) |
| 3 | Write code for reading |
| 4 | Make invalid states impossible |
| 5 | Wrap errors, don't flatten them |
| 6 | Avoid mutable global state |
| 7 | Use concurrency sparingly - async/await + try/catch |
| 8 | Decouple code from the environment |
| 9 | Design for errors |
| 10 | Log only actionable information |
| 11 | Use Dependency Injection |
| 12 | Use the Fluent Interface Pattern |

---

*Inspired by the [Zen of Go](https://bitfieldconsulting.com/posts/go-right-way) - adapted for idiomatic JavaScript.*
