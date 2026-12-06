import { type ScenarioAuth, ScenarioAuthKind } from './scenario-auth.schema';

export interface VariableSource {
    url: string;
    headers?: Record<string, string>;
    body?: string;
}

export interface ScenarioStepLike {
    target: VariableSource;
    extract?: { name: string }[];
}

const VARIABLE_RE = /\{\{(?<name>\w+)\}\}/g;

function variableNamesIn(text: string): string[] {
    return Array.from(text.matchAll(VARIABLE_RE), (match) => match.groups?.['name'] ?? '');
}

function uniqueVariableNames(texts: string[]): string[] {
    const names: string[] = [];

    for (const text of texts) {
        for (const name of variableNamesIn(text)) {
            if (!names.includes(name)) {
                names.push(name);
            }
        }
    }

    return names;
}

function variablesUsedByTarget(target: VariableSource): string[] {
    return uniqueVariableNames([
        target.url,
        target.body ?? '',
        ...Object.values(target.headers ?? {}),
    ]);
}

function authTexts(auth: ScenarioAuth): string[] {
    if (auth.kind === ScenarioAuthKind.BEARER) {
        return [auth.token];
    }
    if (auth.kind === ScenarioAuthKind.BASIC) {
        return [auth.username, auth.password];
    }
    if (auth.kind === ScenarioAuthKind.API_KEY) {
        return [auth.value];
    }

    return [];
}

export function variablesUsedByAuth(auth: ScenarioAuth | undefined): string[] {
    if (auth === undefined) {
        return [];
    }

    return uniqueVariableNames(authTexts(auth));
}

export function missingAuthVariables(
    auth: ScenarioAuth | undefined,
    steps: ScenarioStepLike[],
): string[] {
    const extracted = new Set(
        steps.flatMap((step) => (step.extract ?? []).map((rule) => rule.name)),
    );
    return variablesUsedByAuth(auth).filter((name) => !extracted.has(name));
}

export function missingVariablesByStep(steps: ScenarioStepLike[]): string[][] {
    const extracted = new Set<string>();

    return steps.map((step) => {
        const missing = variablesUsedByTarget(step.target).filter((name) => !extracted.has(name));

        for (const rule of step.extract ?? []) {
            extracted.add(rule.name);
        }

        return missing;
    });
}
