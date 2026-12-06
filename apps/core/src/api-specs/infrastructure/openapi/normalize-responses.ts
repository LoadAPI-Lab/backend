import type { ApiSpecBodyField, ApiSpecEndpointResponse } from '../../domain/api-spec-document';
import { collectBodyFields } from './body-fields';
import { asNode, asString, type DocumentNode, isExtensionKey } from './document-values';
import { resolveReferences } from './json-pointer';
import { isJsonMediaType, pickContentType } from './normalize-request-body';

const SUCCESS_STATUS = /^2(?:\d\d|XX)$/i;

export interface RawResponses {
    readonly value: unknown;
    readonly root: DocumentNode;
}

const orderedStatuses = (responses: DocumentNode, order: string[] | undefined): string[] => {
    const statuses = Object.keys(responses).filter((status) => !isExtensionKey(status));
    if (!order) {
        return statuses;
    }
    return [
        ...order.filter((status) => statuses.includes(status)),
        ...statuses.filter((status) => !order.includes(status)),
    ];
};

const toFields = (status: string, { value, root }: RawResponses): ApiSpecBodyField[] => {
    if (!SUCCESS_STATUS.test(status)) {
        return [];
    }
    const response = asNode(resolveReferences(root, asNode(value)?.[status]));
    const content = asNode(response?.['content']) ?? {};
    const contentType = pickContentType(Object.keys(content));
    if (contentType === undefined || !isJsonMediaType(contentType)) {
        return [];
    }
    const schema = asNode(resolveReferences(root, content[contentType]))?.['schema'];
    return collectBodyFields(schema, root, 'response');
};

export const normalizeResponses = (
    value: unknown,
    raw: RawResponses,
    order: string[] | undefined,
): ApiSpecEndpointResponse[] => {
    const responses = asNode(value) ?? {};
    return orderedStatuses(responses, order).map((status) => {
        const fields = toFields(status, raw);
        return {
            status,
            description: asString(asNode(responses[status])?.['description']) ?? '',
            ...(fields.length > 0 && { fields }),
        };
    });
};
