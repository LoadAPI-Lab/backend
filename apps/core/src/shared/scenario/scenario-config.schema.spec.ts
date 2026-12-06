import { HttpMethod } from '@shared/constants';

import { scenarioConfigSchema } from './scenario-config.schema';
import { MAX_SCENARIO_STEPS } from './scenario-limits';

const login = {
    target: { method: HttpMethod.POST, url: 'https://api.example.com/login' },
    extract: [{ name: 'token', path: 'accessToken' }],
};
const createTask = {
    target: {
        method: HttpMethod.POST,
        url: 'https://api.example.com/tasks',
        headers: { Authorization: 'Bearer {{token}}' },
        body: '{"title":"task-{{$uuid}}"}',
    },
    extract: [{ name: 'taskId', path: 'data.id' }],
};
const getTask = {
    target: { method: HttpMethod.GET, url: 'https://api.example.com/tasks/{{taskId}}' },
};
const getTaskWithoutVars = {
    target: { method: HttpMethod.GET, url: 'https://api.example.com/tasks/1' },
};

describe('scenarioConfigSchema', () => {
    const acceptedCases: { name: string; steps: unknown[] }[] = [
        { name: 'valid chain', steps: [login, createTask, getTask] },
        { name: 'single step without variables', steps: [login] },
        { name: 'variable in a header value', steps: [login, createTask] },
        {
            name: 'exactly the step limit',
            steps: Array.from({ length: MAX_SCENARIO_STEPS }, () => ({
                target: { method: HttpMethod.GET, url: 'https://api.example.com/health' },
            })),
        },
    ];

    const rejectedCases: { name: string; steps: unknown[] }[] = [
        { name: 'no steps', steps: [] },
        { name: 'variable used before it is extracted', steps: [getTask, createTask] },
        { name: 'variable never extracted', steps: [createTask] },
        {
            name: 'step uses its own extracted variable',
            steps: [
                {
                    target: {
                        method: HttpMethod.GET,
                        url: 'https://api.example.com/tasks/{{taskId}}',
                    },
                    extract: [{ name: 'taskId', path: 'id' }],
                },
            ],
        },
        {
            name: 'extract rule without path',
            steps: [
                {
                    target: { method: HttpMethod.GET, url: 'https://api.example.com/me' },
                    extract: [{ name: 'userId', path: '' }],
                },
            ],
        },
        {
            name: 'extract name with a dash',
            steps: [
                {
                    target: { method: HttpMethod.GET, url: 'https://api.example.com/me' },
                    extract: [{ name: 'user-id', path: 'id' }],
                },
            ],
        },
        {
            name: 'invalid target in step',
            steps: [
                login,
                { target: { method: HttpMethod.GET, url: 'https://api.example.com/users/:id' } },
            ],
        },
        {
            name: 'too many steps',
            steps: Array.from({ length: MAX_SCENARIO_STEPS + 1 }, () => ({
                target: { method: HttpMethod.GET, url: 'https://api.example.com/health' },
            })),
        },
    ];

    for (const { name, steps } of acceptedCases) {
        it(`accepts: ${name}`, () => {
            expect(scenarioConfigSchema.safeParse({ steps }).success).toBe(true);
        });
    }

    for (const { name, steps } of rejectedCases) {
        it(`rejects: ${name}`, () => {
            expect(scenarioConfigSchema.safeParse({ steps }).success).toBe(false);
        });
    }

    it('reports the step number and the missing variables in the error message', () => {
        const result = scenarioConfigSchema.safeParse({ steps: [getTask, createTask] });

        expect(result.success).toBe(false);
        expect(result.error?.issues[0]?.message).toBe(
            'step 1 uses variables that no earlier step extracts: taskId',
        );
    });

    describe('auth', () => {
        const parse = (auth: unknown, steps: unknown[] = [login, getTaskWithoutVars]) =>
            scenarioConfigSchema.safeParse({ steps, auth });

        it.each([
            { name: 'none', auth: { kind: 'none' } },
            { name: 'bearer with a literal token', auth: { kind: 'bearer', token: 'abc' } },
            {
                name: 'bearer with an extracted variable',
                auth: { kind: 'bearer', token: '{{token}}' },
            },
            { name: 'basic', auth: { kind: 'basic', username: 'demo', password: 'secret' } },
            {
                name: 'API key in a header',
                auth: { kind: 'apiKey', name: 'X-Api-Key', value: 'k', location: 'header' },
            },
            {
                name: 'API key in the query',
                auth: { kind: 'apiKey', name: 'api_key', value: '{{token}}', location: 'query' },
            },
        ])('accepts $name', ({ auth }) => {
            expect(parse(auth).success).toBe(true);
        });

        it.each([
            { name: 'unknown kind', auth: { kind: 'oauth2' } },
            { name: 'empty bearer token', auth: { kind: 'bearer', token: '  ' } },
            {
                name: 'API key without a name',
                auth: { kind: 'apiKey', name: '', value: 'k', location: 'header' },
            },
            {
                name: 'API key name with a space',
                auth: { kind: 'apiKey', name: 'X Api Key', value: 'k', location: 'header' },
            },
            {
                name: 'API key in the body',
                auth: { kind: 'apiKey', name: 'key', value: 'k', location: 'body' },
            },
        ])('rejects $name', ({ auth }) => {
            expect(parse(auth).success).toBe(false);
        });

        it('rejects auth variables that no step extracts', () => {
            const result = parse({ kind: 'bearer', token: '{{sessionId}}' });

            expect(result.success).toBe(false);
            expect(result.error?.issues[0]).toMatchObject({
                message: 'auth uses variables that no step extracts: sessionId',
                path: ['auth'],
            });
        });

        it('accepts auth variables extracted by a later step', () => {
            const whoAmI = {
                target: { method: HttpMethod.GET, url: 'https://api.example.com/me' },
            };

            expect(parse({ kind: 'bearer', token: '{{token}}' }, [whoAmI, login]).success).toBe(
                true,
            );
        });
    });
});
