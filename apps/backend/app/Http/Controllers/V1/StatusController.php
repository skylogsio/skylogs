<?php

namespace App\Http\Controllers\V1;

use App\Http\Controllers\Controller;
use App\Models\Status;
use App\Models\StatusPage;
use App\Models\User;
use App\Services\StatusService;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Validation\Rule;

class StatusController extends Controller
{
    public function __construct(private readonly StatusService $statusService) {}

    public function pages(Request $request): JsonResponse
    {
        $user = auth()->user();
        $pages = $this->statusService->availablePages($user);

        if ($request->filled('name')) {
            $name = mb_strtolower((string) $request->name);
            $pages = $pages->filter(
                fn (StatusPage $page) => str_contains(mb_strtolower((string) $page->name), $name)
            )->values();
        }

        return response()->json([
            'data' => $pages->map(fn (StatusPage $page) => $this->pagePayload($page))->values(),
        ]);
    }

    public function globalPages(): JsonResponse
    {
        $pages = $this->statusService->globalPagesFromOthers(auth()->user());

        return response()->json([
            'data' => $pages->map(fn (StatusPage $page) => $this->pagePayload($page))->values(),
        ]);
    }

    public function defaultPage(): JsonResponse
    {
        $user = auth()->user();

        return response()->json([
            'data' => $this->pagePayload($this->withOrderedCards($user, $this->statusService->defaultPage($user))),
        ]);
    }

    public function updateDefaultPage(Request $request): JsonResponse
    {
        $data = $request->validate([
            'statusPageId' => ['required', 'string', 'size:24'],
        ]);

        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $data['statusPageId'])->firstOrFail();

        if (! $this->statusService->isAvailable($user, $page)) {
            abort(403);
        }

        $page = $this->statusService->setDefaultPage($user, $page);

        return response()->json([
            'data' => $this->pagePayload($this->withOrderedCards($user, $page)),
        ]);
    }

    public function storePage(Request $request): JsonResponse
    {
        $data = $request->validate([
            'name' => ['required', 'string', 'max:255'],
            'isGlobal' => ['required', 'boolean'],
        ]);

        $page = $this->statusService->createPage(auth()->user(), $data);

        return response()->json(['data' => $this->pagePayload($page)], 201);
    }

    public function showPage(string $id): JsonResponse
    {
        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canView($user, $page)) {
            abort(403);
        }

        $this->statusService->applyPageFlags($user, $page);

        return response()->json([
            'data' => $this->pagePayload($this->withOrderedCards($user, $page)),
        ]);
    }

    public function updatePage(Request $request, string $id): JsonResponse
    {
        $data = $request->validate([
            'name' => ['sometimes', 'required', 'string', 'max:255'],
            'isGlobal' => ['sometimes', 'required', 'boolean'],
        ]);

        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canEdit($user, $page)) {
            abort(403);
        }

        return response()->json([
            'data' => $this->pagePayload($this->statusService->updatePage($user, $page, $data)),
        ]);
    }

    public function destroyPage(string $id): JsonResponse
    {
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canDelete(auth()->user(), $page)) {
            abort(403);
        }

        $this->statusService->deletePage($page);

        return response()->json(['status' => true]);
    }

    public function addPage(string $id): JsonResponse
    {
        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();

        if ($page->isAdminDefault() || ! $page->isGlobal || (string) $page->ownerId === (string) $user->id) {
            abort(403);
        }

        return response()->json([
            'data' => $this->pagePayload($this->statusService->addPage($user, $page)),
        ]);
    }

    public function removeAddedPage(string $id): JsonResponse
    {
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();
        $this->statusService->removeAddedPage(auth()->user(), $page);

        return response()->json(['status' => true]);
    }

    public function updateLayout(Request $request, string $id): JsonResponse
    {
        $data = $request->validate([
            'cardIds' => ['required', 'array'],
            'cardIds.*' => ['required', 'string', 'size:24', 'distinct'],
        ]);

        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canView($user, $page)) {
            abort(403);
        }

        $pageCardIds = Status::query()
            ->where('statusPageId', (string) $page->id)
            ->get()
            ->map(fn (Status $card) => (string) $card->id)
            ->sort()
            ->values()
            ->all();
        $layoutIds = collect($data['cardIds'])->map(fn ($cardId) => (string) $cardId)->sort()->values()->all();

        if ($pageCardIds !== $layoutIds) {
            return response()->json([
                'message' => 'The layout must include every card on this status page.',
                'errors' => ['cardIds' => ['The layout must include every card on this status page.']],
            ], 422);
        }

        $page = $this->statusService->saveLayout($user, $page, $data['cardIds']);

        return response()->json([
            'data' => $this->pagePayload($this->withOrderedCards($user, $page)),
        ]);
    }

    public function index(Request $request): JsonResponse
    {
        $data = $request->validate([
            'perPage' => ['sometimes', 'integer', 'min:1', 'max:100'],
            'name' => ['sometimes', 'string', 'max:255'],
            'statusPageId' => ['sometimes', 'string', 'size:24'],
        ]);

        $user = auth()->user();
        $query = $this->statusService->visibleCardsQuery($user);

        if (! empty($data['name'])) {
            $query->where('name', 'like', '%'.$data['name'].'%');
        }

        if (! empty($data['statusPageId'])) {
            $page = StatusPage::query()->where('_id', $data['statusPageId'])->firstOrFail();

            if (! $this->statusService->canView($user, $page)) {
                abort(403);
            }

            $query->where('statusPageId', (string) $page->id);
        }

        $paginator = $query->paginate((int) ($data['perPage'] ?? 25));
        $paginator->through(fn (Status $status) => $this->cardPayload($this->statusService->applyCardFlags($user, $status)));

        return response()->json($paginator);
    }

    public function show(string $id): JsonResponse
    {
        $user = auth()->user();
        $status = Status::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canViewCard($user, $status)) {
            abort(403);
        }

        return response()->json([
            'data' => $this->cardPayload($this->statusService->applyCardFlags($user, $status)),
        ]);
    }

    public function all(): JsonResponse
    {
        return response()->json(
            $this->statusService->adminDefaultCards()->map(fn (Status $status) => $this->cardPayload($status))->values()
        );
    }

    public function store(Request $request): JsonResponse
    {
        $data = $request->validate([
            'statusPageId' => ['required', 'string', 'size:24'],
            'name' => [
                'required',
                'string',
                'max:255',
                Rule::unique('statuses', 'name')->where('statusPageId', $request->input('statusPageId')),
            ],
            'tags' => ['required', 'array', 'min:1'],
            'tags.*' => ['required', 'string', 'max:120'],
        ]);

        $user = auth()->user();
        $page = StatusPage::query()->where('_id', $data['statusPageId'])->firstOrFail();

        if (! $this->statusService->canEdit($user, $page)) {
            abort(403);
        }

        return response()->json([
            'data' => $this->cardPayload($this->statusService->createCard($user, $page, $data)),
        ], 201);
    }

    public function update(Request $request, string $id): JsonResponse
    {
        $status = Status::query()->where('_id', $id)->firstOrFail();
        $data = $request->validate([
            'name' => [
                'required',
                'string',
                'max:255',
                Rule::unique('statuses', 'name')->where('statusPageId', $status->statusPageId)->ignore($id, '_id'),
            ],
            'tags' => ['required', 'array', 'min:1'],
            'tags.*' => ['required', 'string', 'max:120'],
        ]);

        $user = auth()->user();

        if (! $this->statusService->canEditCard($user, $status)) {
            abort(403);
        }

        return response()->json([
            'data' => $this->cardPayload($this->statusService->updateCard($user, $status, $data)),
        ]);
    }

    public function destroy(string $id): JsonResponse
    {
        $status = Status::query()->where('_id', $id)->firstOrFail();

        if (! $this->statusService->canEditCard(auth()->user(), $status)) {
            abort(403);
        }

        $this->statusService->deleteCard($status);

        return response()->json(['status' => true]);
    }

    private function withOrderedCards(User $user, StatusPage $page): StatusPage
    {
        $cards = $this->statusService->orderedCards($user, $page);
        $page->setRelation('cards', $cards);
        $page->setAttribute('cardIds', $cards->map(fn (Status $card) => (string) $card->id)->all());

        return $page;
    }

    /**
     * @return array<string, mixed>
     */
    private function pagePayload(StatusPage $page): array
    {
        $payload = [
            'id' => $page->id,
            'name' => $page->name,
            'isGlobal' => (bool) $page->isGlobal,
            'ownerId' => $page->ownerId,
            'cardIds' => $page->cardIds ?? [],
            'criticalCount' => (int) ($page->criticalCount ?? 0),
            'isDefault' => (bool) ($page->isDefault ?? false),
            'isAdded' => (bool) ($page->isAdded ?? false),
            'canEdit' => (bool) ($page->canEdit ?? false),
            'canDelete' => (bool) ($page->canDelete ?? false),
            'createdAt' => $page->createdAt,
            'updatedAt' => $page->updatedAt,
        ];

        if ($page->relationLoaded('cards')) {
            $payload['cards'] = $page->cards->map(fn (Status $card) => $this->cardPayload($card))->values();
        }

        return $payload;
    }

    /**
     * @return array<string, mixed>
     */
    private function cardPayload(Status $status): array
    {
        return [
            'id' => $status->id,
            'name' => $status->name,
            'tags' => $status->tags ?? [],
            'statusPageId' => $status->statusPageId,
            'ownerId' => $status->ownerId,
            'criticalCount' => $status->criticalCount ?? 0,
            'warningCount' => $status->warningCount ?? 0,
            'state' => $status->state,
            'alertsTags' => $status->alertsTags ?? [],
            'canEdit' => (bool) ($status->canEdit ?? false),
            'canDelete' => (bool) ($status->canDelete ?? false),
            'createdAt' => $status->createdAt,
            'updatedAt' => $status->updatedAt,
        ];
    }
}
