# The Zen of JavaScript Coding

> Inspired by [Go the right way](https://bitfieldconsulting.com/posts/go-right-way) (Bitfield Consulting)

A practical, opinionated set of principles for writing clean, reliable, idiomatic JavaScript/Typescript - both in Node.js and the browser.

---

## 0. Setup: Use the Svelte Language AI Coding Tools 

https://svelte.dev/docs/ai/overview


## 1. Type every function signature

A signature is the contract a function offers its callers. Write it down in TypeScript: what goes in, what comes out, and what can go wrong. The compiler then checks the first two at every call site, and the third is documented where the caller will see it.

TypeScript has no `throws` clause, so exceptions are declared with a TSDoc `@throws` tag on the function. Editors show it on hover, beside the parameter and return types.

**Guidelines:**

- Annotate every parameter - never leave one to implicit `any`
- Annotate every return type explicitly, including `void` and `Promise<T>`
- Document every exception a caller might need to handle with `@throws {ErrorType}`
- Prefer specific types (unions, literal types, named interfaces) over `string`, `object` or `any`
- Use `unknown` instead of `any` for values you have not validated yet
- Enable `strict` in `tsconfig.json`, and use `<script lang="ts">` in Svelte components

**Example:**

```typescript
// Bad - the caller has to read the body to know what to pass and what to expect
export async function loadConfig(path) {
    const text = await fs.readFile(path, 'utf8');
    return JSON.parse(text);
}

// Good - inputs, output and failure modes are all in the signature
import fs from 'node:fs/promises';

export interface Config {
    port: number;
    dbUrl: string;
}

export class ConfigError extends Error {
    constructor(message: string, options?: ErrorOptions) {
        super(message, options);
        this.name = 'ConfigError';
    }
}

/**
 * Reads and validates a JSON configuration file.
 *
 * @param path - Location of the config file on disk
 * @returns The parsed and validated configuration
 * @throws {ConfigError} If the file cannot be read, is not valid JSON,
 *   or is missing a required field
 */
export async function loadConfig(path: string): Promise<Config> {
    let raw: unknown;
    try {
        raw = JSON.parse(await fs.readFile(path, 'utf8'));
    } catch (err) {
        throw new ConfigError(`Failed to load config from ${path}`, { cause: err });
    }
    return parseConfig(raw);
}

/**
 * @throws {ConfigError} If a required field is missing or has the wrong type
 */
function parseConfig(raw: unknown): Config {
    if (typeof raw !== 'object' || raw === null) {
        throw new ConfigError('Config must be a JSON object');
    }
    const { port, dbUrl } = raw as Record<string, unknown>;
    if (typeof port !== 'number' || typeof dbUrl !== 'string') {
        throw new ConfigError('Config requires a numeric "port" and a string "dbUrl"');
    }
    return { port, dbUrl };
}
```

**Example (functions that cannot fail, and callbacks):**

```typescript
// No @throws tag: this function makes no promise to throw, so callers need no try/catch
export function doubleValues(values: readonly number[]): number[] {
    return values.map(v => v * 2);
}

// Function-typed parameters are typed too, including their own return type
export function createIdGenerator(prefix: string): () => string {
    let counter = 0;
    return (): string => {
        counter += 1;
        return `${prefix}-${counter}`;
    };
}
```

---

## 2. Build modules, not monoliths

Good JavaScript is a constellation of small, composable modules. Your entry point should do almost nothing: load config, wire dependencies, call your core logic.

**Guidelines:**

- Keep modules small and focused
- Export a clean public API; hide internal helpers
- Separate I/O from logic
- Prefer flat directory structures

**Example:**

```typescript
// user-service.ts
export interface User {
    id: string;
    name: string;
    email: string;
}

export interface Db {
    query<T>(sql: string, params: unknown[]): Promise<T[]>;
}

export async function getUser(id: string, db: Db): Promise<User | undefined> {
    const rows = await db.query<User>('SELECT * FROM users WHERE id = ?', [id]);
    return rows[0];
}

// index.ts (entry point)
import { getUser } from './user-service';
import { db } from './db';

async function main(): Promise<void> {
    const id = process.argv[2];
    const user = await getUser(id, db);
    console.log(user);
}

main();
```

---

## 3. Test everything (and enjoy it)

Tests are a design tool, not a chore. If something is hard to test, the design is wrong.

**Guidelines:**

- Test through the public API, not internals
- Keep tests small and readable
- Use Vitest for speed and clarity
- Avoid mocking unless necessary

**Example (Vitest):**

```typescript
// sum.ts
export function sum(a: number, b: number): number {
    return a + b;
}

// sum.test.ts
import { describe, test, expect } from 'vitest';
import { sum } from './sum';

describe('sum', () => {
    test('adds two numbers', () => {
        expect(sum(2, 3)).toBe(5);
    });
});
```

---

## 4. Write code for reading

Readable code is better than clever code. JavaScript's flexibility makes clarity essential.

**Guidelines:**

- Prefer descriptive names
- Keep functions at one level of abstraction
- Extract "paperwork" into helpers
- Comment *why*, not *what*

**Example (prefer descriptive names):**

```typescript
// Bad
function h(u: number[]): number[] {
    return u.map(x => x * 2);
}

// Good
function doubleValues(values: readonly number[]): number[] {
    return values.map(v => v * 2);
}
```

**Example (keep functions at one level of abstraction):**

```typescript
interface OrderItem {
    name: string;
    price: number;
}

interface Order {
    id: string;
    items: OrderItem[];
}

interface PricedOrder extends Order {
    total: number;
}

interface OrderConfirmation {
    orderId: string;
    total: number;
}

// Bad - mixes high-level flow with low-level details
async function processOrder(order: Order): Promise<OrderConfirmation> {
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

/** @throws {Error} If the server rejects the order */
async function processOrder(order: Order): Promise<OrderConfirmation> {
    const total = calculateTotal(order.items);
    return submitOrder({ ...order, total });
}

function calculateTotal(items: readonly OrderItem[]): number {
    const subtotal = items.reduce((sum, item) => sum + item.price, 0);
    const tax = subtotal * 0.08;
    return subtotal + tax;
}

/** @throws {Error} If the server rejects the order */
async function submitOrder(order: PricedOrder): Promise<OrderConfirmation> {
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

```typescript
interface CalendarEvent {
    name: string;
    startDate: Date;
    endDate: Date;
}

// The inputs arrive unvalidated (from a form, say), so they are typed `unknown`

// Bad - validation "paperwork" clutters the main logic
function createEvent(name: unknown, startDate: unknown, endDate: unknown): CalendarEvent {
    if (typeof name !== 'string' || name.trim() === '') {
        throw new Error('Event name must be a non-empty string');
    }
    if (!(startDate instanceof Date) || isNaN(startDate.getTime())) {
        throw new Error('Start date must be a valid Date');
    }
    if (!(endDate instanceof Date) || isNaN(endDate.getTime())) {
        throw new Error('End date must be a valid Date');
    }
    if (endDate <= startDate) {
        throw new Error('End date must be after start date');
    }
    return { name: name.trim(), startDate, endDate };
}

// Good - validation extracted to helpers

/** @throws {Error} If value is not a non-empty string */
function requireNonEmptyString(value: unknown, fieldName: string): string {
    if (typeof value !== 'string' || value.trim() === '') {
        throw new Error(`${fieldName} must be a non-empty string`);
    }
    return value.trim();
}

/** @throws {Error} If value is not a valid Date */
function requireValidDate(value: unknown, fieldName: string): Date {
    if (!(value instanceof Date) || isNaN(value.getTime())) {
        throw new Error(`${fieldName} must be a valid Date`);
    }
    return value;
}

/** @throws {Error} If any field is invalid, or the event ends before it starts */
function createEvent(name: unknown, startDate: unknown, endDate: unknown): CalendarEvent {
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

## 5. Make invalid states impossible

Design your APIs so misuse is difficult or impossible.

**Guidelines:**

- Use factory functions to enforce invariants
- Validate early and fail fast
- Avoid objects with many optional fields
- Prefer explicit parameters

**Example (factory functions to enforce invariants):**

```typescript
type AccountStatus = 'active' | 'closed';

// Bad - plain object allows invalid states
interface AccountData {
    balance: number;
    status: AccountStatus;
}

const account: AccountData = {
    balance: 100,
    status: 'active'
};
account.balance = -500;     // Nothing prevents negative balance
account.status = 'closed';  // Nothing prevents closing an account that still holds money
// The union type rejects 'banana', but types alone cannot enforce rules like these

// Good - factory function enforces invariants
interface Account {
    getBalance(): number;
    /** @throws {Error} If amount is not positive */
    deposit(amount: number): void;
    /** @throws {Error} If amount is not positive or exceeds the balance */
    withdraw(amount: number): void;
    /** @throws {Error} If the balance is not zero */
    close(): void;
    getStatus(): AccountStatus;
}

/** @throws {Error} If initialBalance is negative */
function createAccount(initialBalance: number): Account {
    if (initialBalance < 0) {
        throw new Error('Initial balance cannot be negative');
    }

    // can only be read/modified through the returned methods
    let balance = initialBalance;
    let status: AccountStatus = 'active';

    return {
        getBalance(): number {
            return balance;
        },

        deposit(amount: number): void {
            if (amount <= 0) {
                throw new Error('Deposit amount must be positive');
            }
            balance += amount;
        },

        withdraw(amount: number): void {
            if (amount <= 0) {
                throw new Error('Withdrawal amount must be positive');
            }
            if (amount > balance) {
                throw new Error('Insufficient funds');
            }
            balance -= amount;
        },

        close(): void {
            if (balance !== 0) {
                throw new Error('Cannot close account with non-zero balance');
            }
            status = 'closed';
        },

        getStatus(): AccountStatus {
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

```typescript
interface UserInput {
    name?: string;
    email?: string;
}

interface User {
    name: string;
    email: string;
}

/** @throws {Error} If name or email is missing */
function createUser({ name, email }: UserInput): User {
    if (!name || !email) {
        throw new Error('User must have name and email');
    }
    return { name, email };
}

const user = createUser({ name: 'Alice', email: 'a@example.com' });
```

---

## 6. Wrap errors, don't flatten them

Modern JavaScript (since ECMAScript 2022) supports error causes - use them. Preserve the original error while adding context.

**Guidelines:**

- Use `new Error(message, { cause })`
- Create custom error classes for sentinel cases
- Never match errors by string

**Example:**

```typescript
import fs from 'node:fs/promises';

/** @throws {Error} If the file cannot be read or parsed; the original error is the cause */
export async function loadConfig(path: string): Promise<unknown> {
    try {
        const text = await fs.readFile(path, 'utf8');
        return JSON.parse(text);
    } catch (err) {
        throw new Error(`Failed to load config from ${path}`, { cause: err });
    }
}
```

---

## 7. Avoid mutable global state

Globals are invisible dependencies. They make testing harder and bugs sneakier.

**Guidelines:**

- Avoid module-level mutable variables
- Prefer dependency injection
- Don't mutate `global`, `process`, or built-ins
- Avoid singletons unless stateless

**Example:**

```typescript
// Instead of:
let counter = 0;
export function nextId(): number {
    return counter++;
}

// Prefer:
export function createIdGenerator(): () => string {
    let counter = 0;
    return (): string => {
        counter += 1;
        return `id-${counter}`;
    };
}
```

---

## 8. Use concurrency sparingly - and always with async/await inside try/catch

Async code is powerful but easy to misuse. The safest default is simple: use `async/await` and wrap every awaited operation in `try/catch`.

**Guidelines:**

- Prefer `async/await` over raw Promises
- Wrap awaited operations in `try/catch`
- Avoid "fire-and-forget" Promises
- Use `Promise.all` only for independent tasks
- Use `AbortController` for cancellation

**Example:**

```typescript
interface User {
    id: string;
    name: string;
}

interface UserApi {
    getUser(id: string): Promise<User>;
}

/** @throws {Error} If the API call fails; the original error is the cause */
async function fetchUser(id: string, api: UserApi): Promise<User> {
    try {
        const user = await api.getUser(id);
        return user;
    } catch (err) {
        throw new Error(`Failed to fetch user ${id}`, { cause: err });
    }
}

/** @throws {Error} If any of the fetches fails */
async function fetchAll(ids: readonly string[], api: UserApi): Promise<User[]> {
    try {
        return await Promise.all(ids.map(id => fetchUser(id, api)));
    } catch (err) {
        console.error('One of the fetches failed', err);
        throw err;
    }
}
```

**Example (AbortController for cancellation):**

```typescript
// A caught value is `unknown`, so narrow it before reading `.name`
function isAbortError(err: unknown): err is Error {
    return err instanceof Error && err.name === 'AbortError';
}

/** @throws {Error} If the request fails or times out */
async function fetchWithTimeout(url: string, timeoutMs = 5000): Promise<unknown> {
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), timeoutMs);

    try {
        const response = await fetch(url, { signal: controller.signal });
        return await response.json();
    } catch (err) {
        if (isAbortError(err)) {
            throw new Error(`Request to ${url} timed out after ${timeoutMs}ms`);
        }
        throw err;
    } finally {
        clearTimeout(timeoutId);
    }
}

// Manual cancellation - the caller decides when to abort

/** @throws {Error} If the request fails; an `AbortError` if it is cancelled */
async function loadData(url: string, signal: AbortSignal): Promise<unknown> {
    const response = await fetch(url, { signal });
    return response.json();
}

// In a component or event handler
const controller = new AbortController();

try {
    const data = await loadData('/api/data', controller.signal);
} catch (err) {
    if (!isAbortError(err)) throw err;
}

// Later, if the user navigates away or clicks cancel:
controller.abort();
```

---

## 9. Decouple code from the environment

Modules shouldn't know about environment variables, CLI args, or global browser state.

**Guidelines:**

- Read `process.env` only in the entry point
- Pass configuration explicitly
- Avoid filesystem assumptions in shared modules
- Prefer bundling assets over runtime file reads

**Example:**

```typescript
// config.ts
export interface Config {
    port: number;
    dbUrl: string | undefined;
}

export function createConfig(env: Record<string, string | undefined>): Config {
    return {
        port: Number(env.PORT ?? 3000),
        dbUrl: env.DB_URL,
    };
}

// index.ts
import { createConfig } from './config';

async function main(): Promise<void> {
    const config = createConfig(process.env);
    console.log(config);
}

main();
```

---

## 10. Design for errors

JavaScript's error culture is inconsistent - fix that in your own code.

**Guidelines:**

- Never ignore rejected promises
- Provide helpful error messages
- Retry transient failures when appropriate
- Don't use exceptions for control flow

**Example:**

```typescript
// No @throws: a parse failure is part of the return type, not an exception
export async function safeJsonParse(text: string): Promise<unknown> {
    try {
        return JSON.parse(text);
    } catch {
        return null; // predictable fallback
    }
}
```

---

## 11. Log only actionable information

Logs should help someone fix a problem - not drown them in noise.

**Guidelines:**

- Log only what's actionable
- Use structured logs (JSON) in production
- Never log secrets
- Use tracing for request-scoped debugging

**Example:**

```typescript
export function logError(err: Error, context: Record<string, unknown> = {}): void {
    console.error(JSON.stringify({
        level: 'error',
        message: err.message,
        context,
        timestamp: new Date().toISOString(),
    }));
}
```

---

## 12. Use Dependency Injection to keep code pure, testable, and extensible

Dependency Injection (DI) keeps modules clean, predictable, and easy to test. Instead of creating dependencies inside your module, accept them as parameters.

**Guidelines:**

- Never create dependencies inside your module - accept them as parameters
- Prefer factory functions (`createX`) to construct services
- Inject everything that varies: storage, ID generators, clocks, HTTP clients
- Keep modules pure and free of global state
- Describe each dependency with an interface, so any implementation that fits can be injected

### Example: A Task Service Built with Dependency Injection

**1. The service module:**

```typescript
// task-service.ts
export interface Task {
    id: string;
    title: string;
    done: boolean;
}

export interface TaskStorage {
    save(task: Task): Promise<void>;
    load(id: string): Promise<Task | null>;
    list(): Promise<Task[]>;
}

export interface TaskServiceDeps {
    generateId: () => string;
    storage: TaskStorage;
}

export interface TaskService {
    /** @throws {Error} If title is empty */
    createTask(title: string): Promise<Task>;
    getTask(id: string): Promise<Task | null>;
    /** @throws {Error} If no task has the given id */
    markDone(id: string): Promise<Task>;
    listTasks(): Promise<Task[]>;
}

export function createTaskService({ generateId, storage }: TaskServiceDeps): TaskService {
    return {
        async createTask(title: string): Promise<Task> {
            if (!title) {
                throw new Error('Task must have a title');
            }

            const id = generateId();
            const task: Task = { id, title, done: false };

            await storage.save(task);
            return task;
        },

        async getTask(id: string): Promise<Task | null> {
            return storage.load(id);
        },

        async markDone(id: string): Promise<Task> {
            const task = await storage.load(id);
            if (!task) {
                throw new Error(`Task ${id} not found`);
            }

            const updated: Task = { ...task, done: true };
            await storage.save(updated);
            return updated;
        },

        async listTasks(): Promise<Task[]> {
            return storage.list();
        }
    };
}
```

**2. ID generator dependency:**

```typescript
// createIdGenerator.ts
export function createIdGenerator(): () => string {
    let counter = 0;
    return (): string => {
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

```typescript
// memory-storage.ts
import type { Task, TaskStorage } from './task-service';

export function createMemoryStorage(): TaskStorage {
    const store = new Map<string, Task>();

    return {
        async save(task: Task): Promise<void> {
            store.set(task.id, task);
        },

        async load(id: string): Promise<Task | null> {
            return store.get(id) ?? null;
        },

        async list(): Promise<Task[]> {
            return Array.from(store.values());
        }
    };
}
```

**4. User code wiring everything together:**

```typescript
// index.ts
import { createIdGenerator } from './createIdGenerator';
import { createMemoryStorage } from './memory-storage';
import { createTaskService } from './task-service';

async function main(): Promise<void> {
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

```typescript
// task-service.test.ts
import { describe, test, expect } from 'vitest';
import { createTaskService, type Task, type TaskStorage } from './task-service';

function createFakeStorage(): TaskStorage {
    const store = new Map<string, Task>();
    return {
        async save(task: Task): Promise<void> { store.set(task.id, task); },
        async load(id: string): Promise<Task | null> { return store.get(id) ?? null; },
        async list(): Promise<Task[]> { return Array.from(store.values()); }
    };
}

describe('task service', () => {
    test('creates a task', async () => {
        const generateId = (): string => 'id-1';
        const storage = createFakeStorage();

        const tasks = createTaskService({ generateId, storage });

        const task = await tasks.createTask('Test');
        expect(task).toEqual({ id: 'id-1', title: 'Test', done: false });
    });
});
```

No mocks. No globals. No setup pain. And because the fake is typed as `TaskStorage`, it cannot drift from the real storage without failing to compile.

---

## 13. Use the Fluent Interface Pattern

A fluent interface makes configuration read like a sentence. When each method returns the same object, callers can chain setup steps without burying options in a giant argument list or a fragile configuration object.

**Guidelines:**

- Return `this` from mutation methods, and declare the return type as `this` so chaining still type-checks in subclasses
- Keep each method focused on a single change
- Use fluent APIs for configuration and assembly, not for business logic

**Example:**

```typescript
interface Query {
    filters: string[];
    limit: number;
    order: string;
}

class QueryBuilder {
    // Private fields, so the state cannot collide with the methods of the same name
    #filters: string[] = [];
    #limit = 10;
    #order = 'created_at';

    where(expr: string): this {
        this.#filters.push(expr);
        return this;
    }

    limit(n: number): this {
        this.#limit = n;
        return this;
    }

    orderBy(column: string): this {
        this.#order = column;
        return this;
    }

    build(): Query {
        return {
            filters: [...this.#filters],
            limit: this.#limit,
            order: this.#order,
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
| 1 | Type every function signature |
| 2 | Build modules, not monoliths |
| 3 | Test everything (and enjoy it) |
| 4 | Write code for reading |
| 5 | Make invalid states impossible |
| 6 | Wrap errors, don't flatten them |
| 7 | Avoid mutable global state |
| 8 | Use concurrency sparingly - async/await + try/catch |
| 9 | Decouple code from the environment |
| 10 | Design for errors |
| 11 | Log only actionable information |
| 12 | Use Dependency Injection |
| 13 | Use the Fluent Interface Pattern |

---

*Inspired by the [Zen of Go](https://bitfieldconsulting.com/posts/go-right-way) - adapted for idiomatic JavaScript.*
