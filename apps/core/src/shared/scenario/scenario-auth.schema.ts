import { z } from 'zod/v4';

export const ScenarioAuthKind = {
    NONE: 'none',
    BEARER: 'bearer',
    BASIC: 'basic',
    API_KEY: 'apiKey',
} as const;
export type ScenarioAuthKind = (typeof ScenarioAuthKind)[keyof typeof ScenarioAuthKind];

export const ApiKeyLocation = {
    HEADER: 'header',
    QUERY: 'query',
} as const;
export type ApiKeyLocation = (typeof ApiKeyLocation)[keyof typeof ApiKeyLocation];

const API_KEY_LOCATIONS = [ApiKeyLocation.HEADER, ApiKeyLocation.QUERY] as const;
const HEADER_NAME_RE = /^[\w!#$%&'*+.^`|~-]+$/;

const AUTH_DESCRIPTION =
    'Auth applied to every step. A step header (or query parameter for an API key in the query) ' +
    'with the same name overrides it. Values may use {{variables}} extracted by steps; ' +
    'until they are extracted, steps run without auth';

export const scenarioAuthSchema = z
    .discriminatedUnion('kind', [
        z.object({ kind: z.literal(ScenarioAuthKind.NONE) }),
        z.object({
            kind: z.literal(ScenarioAuthKind.BEARER),
            token: z.string().trim().nonempty('bearer token must not be empty'),
        }),
        z.object({
            kind: z.literal(ScenarioAuthKind.BASIC),
            username: z.string(),
            password: z.string(),
        }),
        z.object({
            kind: z.literal(ScenarioAuthKind.API_KEY),
            name: z
                .string()
                .trim()
                .regex(HEADER_NAME_RE, 'API key name must be a valid header or parameter name'),
            value: z.string(),
            location: z.enum(API_KEY_LOCATIONS),
        }),
    ])
    .describe(AUTH_DESCRIPTION);

export type ScenarioAuth = z.infer<typeof scenarioAuthSchema>;

export const scenarioAuthResponseSchema = z
    .discriminatedUnion('kind', [
        z.object({ kind: z.literal(ScenarioAuthKind.NONE) }),
        z.object({ kind: z.literal(ScenarioAuthKind.BEARER), token: z.string() }),
        z.object({
            kind: z.literal(ScenarioAuthKind.BASIC),
            username: z.string(),
            password: z.string(),
        }),
        z.object({
            kind: z.literal(ScenarioAuthKind.API_KEY),
            name: z.string(),
            value: z.string(),
            location: z.enum(API_KEY_LOCATIONS),
        }),
    ])
    .describe(AUTH_DESCRIPTION);
