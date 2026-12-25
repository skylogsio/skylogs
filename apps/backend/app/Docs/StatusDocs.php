<?php

namespace App\Docs;

use OpenApi\Attributes as OA;

#[OA\Tag(
    name: 'Status',
    description: 'Status pages contain cards. Each card aggregates alerts by tags. isGlobal marks a page as shareable. The admin default page has ownerId null and isGlobal true.'
)]
class StatusDocs
{
    #[OA\Get(
        path: '/api/v1/status/all',
        operationId: 'getPublicStatusList',
        summary: 'List admin default status page cards',
        description: 'No JWT required. Returns the cards on the admin default page as a JSON array. canEdit and canDelete are false.',
        security: [],
        tags: ['Status'],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Admin default status page cards',
                content: new OA\JsonContent(type: 'array', items: new OA\Items(ref: '#/components/schemas/StatusCard'))
            ),
        ]
    )]
    public function statusAll() {}

    #[OA\Get(
        path: '/api/v1/status',
        operationId: 'getStatusCards',
        summary: 'List status cards (paginated)',
        description: 'Members see cards on available pages. Owner and manager see every card. Filter by statusPageId only when the caller can view that page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'page', in: 'query', schema: new OA\Schema(type: 'integer', default: 1)),
            new OA\Parameter(name: 'perPage', in: 'query', schema: new OA\Schema(type: 'integer', default: 25, maximum: 100)),
            new OA\Parameter(name: 'name', in: 'query', schema: new OA\Schema(type: 'string')),
            new OA\Parameter(name: 'statusPageId', in: 'query', schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Paginated status cards',
                content: new OA\JsonContent(ref: '#/components/schemas/PaginatedStatusCards')
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function index() {}

    #[OA\Get(
        path: '/api/v1/status/{id}',
        operationId: 'getStatusCard',
        summary: 'Get status card by id',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Status card',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusCard')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function show() {}

    #[OA\Post(
        path: '/api/v1/status',
        operationId: 'createStatusCard',
        summary: 'Create status card',
        description: 'Requires edit access on the target page. Card name must be unique on that page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        requestBody: new OA\RequestBody(
            required: true,
            content: new OA\JsonContent(ref: '#/components/schemas/StatusCardInput')
        ),
        responses: [
            new OA\Response(
                response: 201,
                description: 'Created',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusCard')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function store() {}

    #[OA\Put(
        path: '/api/v1/status/{id}',
        operationId: 'updateStatusCard',
        summary: 'Update status card',
        description: 'Updates name and tags. The card stays on its current page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        requestBody: new OA\RequestBody(
            required: true,
            content: new OA\JsonContent(ref: '#/components/schemas/StatusCardUpdateInput')
        ),
        responses: [
            new OA\Response(
                response: 200,
                description: 'Updated',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusCard')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function update() {}

    #[OA\Delete(
        path: '/api/v1/status/{id}',
        operationId: 'deleteStatusCard',
        summary: 'Delete status card',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(response: 200, description: 'Deleted', content: new OA\JsonContent(ref: '#/components/schemas/StatusResponse')),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function destroy() {}

    #[OA\Get(
        path: '/api/v1/status-page',
        operationId: 'getAvailableStatusPages',
        summary: 'List available status pages',
        description: 'Returns the admin default page, the caller pages, and added isGlobal pages. Each page includes criticalCount. cards is omitted; use GET /api/v1/status-page/{id} for cards.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'name', in: 'query', schema: new OA\Schema(type: 'string')),
        ],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Available status pages',
                content: new OA\JsonContent(
                    properties: [
                        new OA\Property(property: 'data', type: 'array', items: new OA\Items(ref: '#/components/schemas/StatusPageDocument')),
                    ]
                )
            ),
        ]
    )]
    public function pages() {}

    #[OA\Post(
        path: '/api/v1/status-page',
        operationId: 'createStatusPageDocument',
        summary: 'Create a status page',
        description: 'Creates a page owned by the caller. isGlobal true makes it appear in other users GET /api/v1/status-page/global list.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        requestBody: new OA\RequestBody(required: true, content: new OA\JsonContent(ref: '#/components/schemas/StatusPageDocumentInput')),
        responses: [
            new OA\Response(
                response: 201,
                description: 'Created. cards is omitted.',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function storePage() {}

    #[OA\Get(
        path: '/api/v1/status-page/default',
        operationId: 'getDefaultStatusPage',
        summary: 'Get the caller default status page',
        description: 'Returns the default page with cards and cardIds ordered by the caller layout. Falls back to the admin default page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Default status page',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
        ]
    )]
    public function defaultPage() {}

    #[OA\Put(
        path: '/api/v1/status-page/default',
        operationId: 'updateDefaultStatusPage',
        summary: 'Set the caller default status page',
        description: 'Personal default. The page must already be available to the caller. Does not change other users defaults.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        requestBody: new OA\RequestBody(
            required: true,
            content: new OA\JsonContent(
                required: ['statusPageId'],
                properties: [new OA\Property(property: 'statusPageId', type: 'string', pattern: '^[0-9a-fA-F]{24}$')]
            )
        ),
        responses: [
            new OA\Response(
                response: 200,
                description: 'Updated default, with cards ordered by the caller layout',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function updateDefaultPage() {}

    #[OA\Get(
        path: '/api/v1/status-page/global',
        operationId: 'getGlobalStatusPages',
        summary: 'List isGlobal status pages created by other users',
        description: 'Excludes the admin default page and the caller own pages. cards is omitted.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Shareable status pages',
                content: new OA\JsonContent(
                    properties: [
                        new OA\Property(property: 'data', type: 'array', items: new OA\Items(ref: '#/components/schemas/StatusPageDocument')),
                    ]
                )
            ),
        ]
    )]
    public function globalPages() {}

    #[OA\Get(
        path: '/api/v1/status-page/{id}',
        operationId: 'getStatusPageDocument',
        summary: 'Get a status page by id',
        description: 'Returns the page with cards and cardIds ordered by the caller layout. Members can view the admin default page, their own pages, and added isGlobal pages. Owner and manager can view every page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Status page',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function showPage() {}

    #[OA\Put(
        path: '/api/v1/status-page/{id}',
        operationId: 'updateStatusPageDocument',
        summary: 'Update a status page',
        description: 'Owner, manager, or the page owner may update name and isGlobal. The admin default page stays isGlobal true. Setting isGlobal false removes the page from other users added lists.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        requestBody: new OA\RequestBody(required: true, content: new OA\JsonContent(ref: '#/components/schemas/StatusPageDocumentUpdateInput')),
        responses: [
            new OA\Response(
                response: 200,
                description: 'Updated. cards is omitted.',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function updatePage() {}

    #[OA\Delete(
        path: '/api/v1/status-page/{id}',
        operationId: 'deleteStatusPageDocument',
        summary: 'Delete a status page',
        description: 'Deletes the page and its cards. The admin default page cannot be deleted.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(response: 200, description: 'Deleted', content: new OA\JsonContent(ref: '#/components/schemas/StatusResponse')),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function destroyPage() {}

    #[OA\Post(
        path: '/api/v1/status-page/{id}/add',
        operationId: 'addStatusPage',
        summary: 'Add another user isGlobal status page',
        description: 'Adds the page to the caller available list for viewing. Ownership and edit rights stay with the original owner. The admin default page and the caller own pages cannot be added.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(
                response: 200,
                description: 'Added. cards is omitted.',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function addPage() {}

    #[OA\Delete(
        path: '/api/v1/status-page/{id}/add',
        operationId: 'removeAddedStatusPage',
        summary: 'Remove an added status page',
        description: 'Removes the page from the caller available list. If it was the caller default, the default falls back to the admin page.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        responses: [
            new OA\Response(response: 200, description: 'Removed', content: new OA\JsonContent(ref: '#/components/schemas/StatusResponse')),
            new OA\Response(response: 404, description: 'Not Found'),
        ]
    )]
    public function removeAddedPage() {}

    #[OA\Put(
        path: '/api/v1/status-page/{id}/layout',
        operationId: 'updateStatusPageLayout',
        summary: 'Save the caller card layout for a status page',
        description: 'Personal card order. cardIds must include every card currently on the page, with no extras or duplicates. Other users layouts are unchanged.',
        security: [['bearerAuth' => []]],
        tags: ['Status'],
        parameters: [
            new OA\Parameter(name: 'id', in: 'path', required: true, schema: new OA\Schema(type: 'string', pattern: '^[0-9a-fA-F]{24}$')),
        ],
        requestBody: new OA\RequestBody(
            required: true,
            content: new OA\JsonContent(ref: '#/components/schemas/StatusPageLayoutInput')
        ),
        responses: [
            new OA\Response(
                response: 200,
                description: 'Layout saved, with cards in the new order',
                content: new OA\JsonContent(
                    properties: [new OA\Property(property: 'data', ref: '#/components/schemas/StatusPageDocument')]
                )
            ),
            new OA\Response(response: 403, description: 'Forbidden'),
            new OA\Response(response: 404, description: 'Not Found'),
            new OA\Response(response: 422, description: 'Validation error'),
        ]
    )]
    public function updateLayout() {}
}

#[OA\Schema(
    schema: 'StatusCard',
    properties: [
        new OA\Property(property: 'id', type: 'string'),
        new OA\Property(property: 'name', type: 'string'),
        new OA\Property(property: 'tags', type: 'array', items: new OA\Items(type: 'string')),
        new OA\Property(property: 'statusPageId', type: 'string'),
        new OA\Property(property: 'ownerId', type: 'string', nullable: true),
        new OA\Property(property: 'criticalCount', description: 'Number of matching alerts currently critical', type: 'integer'),
        new OA\Property(property: 'warningCount', description: 'Number of matching alerts currently warning', type: 'integer'),
        new OA\Property(property: 'state', ref: '#/components/schemas/AlertRuleState'),
        new OA\Property(property: 'alertsTags', type: 'array', items: new OA\Items(type: 'string')),
        new OA\Property(property: 'canEdit', type: 'boolean'),
        new OA\Property(property: 'canDelete', type: 'boolean'),
        new OA\Property(property: 'createdAt', type: 'string', format: 'date-time'),
        new OA\Property(property: 'updatedAt', type: 'string', format: 'date-time'),
    ]
)]
#[OA\Schema(
    schema: 'StatusCardInput',
    required: ['statusPageId', 'name', 'tags'],
    properties: [
        new OA\Property(property: 'statusPageId', type: 'string', pattern: '^[0-9a-fA-F]{24}$'),
        new OA\Property(property: 'name', type: 'string', maxLength: 255),
        new OA\Property(property: 'tags', description: 'Non-empty array of tag names to aggregate alerts', type: 'array', minItems: 1, items: new OA\Items(type: 'string', maxLength: 120)),
    ]
)]
#[OA\Schema(
    schema: 'StatusCardUpdateInput',
    required: ['name', 'tags'],
    properties: [
        new OA\Property(property: 'name', type: 'string', maxLength: 255),
        new OA\Property(property: 'tags', description: 'Non-empty array of tag names to aggregate alerts', type: 'array', minItems: 1, items: new OA\Items(type: 'string', maxLength: 120)),
    ]
)]
#[OA\Schema(
    schema: 'PaginatedStatusCards',
    properties: [
        new OA\Property(property: 'current_page', type: 'integer'),
        new OA\Property(property: 'data', type: 'array', items: new OA\Items(ref: '#/components/schemas/StatusCard')),
        new OA\Property(property: 'total', type: 'integer'),
    ]
)]
#[OA\Schema(
    schema: 'StatusPageDocument',
    properties: [
        new OA\Property(property: 'id', type: 'string'),
        new OA\Property(property: 'name', type: 'string'),
        new OA\Property(property: 'isGlobal', type: 'boolean'),
        new OA\Property(property: 'ownerId', type: 'string', nullable: true),
        new OA\Property(property: 'cardIds', description: 'On get, default, and layout responses this follows the caller layout. On list, create, update, and add it is the stored page order.', type: 'array', items: new OA\Items(type: 'string')),
        new OA\Property(property: 'criticalCount', description: 'Number of cards on this page whose state is critical', type: 'integer'),
        new OA\Property(property: 'cards', description: 'Present on GET by id, GET default, PUT default, and PUT layout. Omitted on list, create, update, and add.', type: 'array', items: new OA\Items(ref: '#/components/schemas/StatusCard')),
        new OA\Property(property: 'isDefault', type: 'boolean'),
        new OA\Property(property: 'isAdded', type: 'boolean'),
        new OA\Property(property: 'canEdit', type: 'boolean'),
        new OA\Property(property: 'canDelete', type: 'boolean'),
        new OA\Property(property: 'createdAt', type: 'string', format: 'date-time'),
        new OA\Property(property: 'updatedAt', type: 'string', format: 'date-time'),
    ]
)]
#[OA\Schema(
    schema: 'StatusPageDocumentInput',
    required: ['name', 'isGlobal'],
    properties: [
        new OA\Property(property: 'name', type: 'string', maxLength: 255),
        new OA\Property(property: 'isGlobal', type: 'boolean'),
    ]
)]
#[OA\Schema(
    schema: 'StatusPageDocumentUpdateInput',
    properties: [
        new OA\Property(property: 'name', type: 'string', maxLength: 255),
        new OA\Property(property: 'isGlobal', type: 'boolean'),
    ]
)]
#[OA\Schema(
    schema: 'StatusPageLayoutInput',
    required: ['cardIds'],
    properties: [
        new OA\Property(
            property: 'cardIds',
            description: 'Every card id currently on the page, in the desired order',
            type: 'array',
            items: new OA\Items(type: 'string', pattern: '^[0-9a-fA-F]{24}$')
        ),
    ]
)]
class StatusSchemasDoc {}
