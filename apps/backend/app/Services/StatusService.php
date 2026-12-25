<?php

namespace App\Services;

use App\Models\AlertRule;
use App\Models\Status;
use App\Models\StatusHistory;
use App\Models\StatusPage;
use App\Models\User;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Support\Collection;

class StatusService
{
    public function refresh()
    {
        $statuses = Status::get();
        $result = collect();
        foreach ($statuses as $status) {
            $query = AlertRule::query();

            $tags = $status->tags;

            if ($tags) {
                $query = $query->where('tags', 'all', $tags);
            }

            $alerts = $query->get();

            $numberCritical = 0;
            $numberWarning = 0;
            $isCritical = false;
            $isWarning = false;

            $alertTags = collect();

            foreach ($alerts as $alert) {
                [$alertState, $alertCount] = $alert->getStatus();
                if ($alertState == AlertRule::WARNING) {
                    $isWarning = true;
                    $numberWarning++;
                } elseif ($alertState == AlertRule::CRITICAL) {
                    $isCritical = true;
                    $numberCritical++;
                    $alertTags = $alertTags->merge($alert->tags ?? []);
                }
            }

            if ($isCritical) {
                $statusState = AlertRule::CRITICAL;
            } elseif ($isWarning) {
                $statusState = AlertRule::WARNING;
            } else {
                $statusState = AlertRule::RESOlVED;
            }

            $alertTags = $alertTags->unique()->reject(function ($alertTag) use ($tags) {
                return in_array($alertTag, $tags);
            })->values();
            $status->alertsTags = $alertTags->toArray();
            $status->state = $statusState;
            $status->criticalCount = $numberCritical;
            $status->warningCount = $numberWarning;

            if ($status->isDirty()) {

                $status->save();
                StatusHistory::create([
                    'statusId' => $status->id,
                    'alertRuleIds' => $alerts->pluck('id')->toArray(),
                    'criticalCount' => $status->criticalCount,
                    'alertsTags' => $status->alertsTags ?? [],
                    'warningCount' => $status->warningCount,
                ]);
            }

        }

        return $result;
    }

    public function ensureAdminDefaultPage(): StatusPage
    {
        $page = StatusPage::query()
            ->whereNull('ownerId')
            ->where('isGlobal', true)
            ->first();

        if ($page === null) {
            $page = StatusPage::create([
                'name' => 'Status',
                'isGlobal' => true,
                'ownerId' => null,
                'cardIds' => [],
            ]);
        }

        $this->attachOrphanCards($page);

        return $page->fresh();
    }

    public function canView(User $user, StatusPage $page): bool
    {
        if ($user->isAdmin() || $page->isAdminDefault() || (string) $page->ownerId === (string) $user->id) {
            return true;
        }

        return $page->isGlobal && in_array((string) $page->id, $this->addedPageIds($user), true);
    }

    public function canEdit(User $user, StatusPage $page): bool
    {
        if ($page->isAdminDefault()) {
            return $user->isAdmin();
        }

        return $user->isAdmin() || (string) $page->ownerId === (string) $user->id;
    }

    public function canDelete(User $user, StatusPage $page): bool
    {
        return ! $page->isAdminDefault() && $this->canEdit($user, $page);
    }

    public function applyPageFlags(User $user, StatusPage $page): StatusPage
    {
        $page->setAttribute('canEdit', $this->canEdit($user, $page));
        $page->setAttribute('canDelete', $this->canDelete($user, $page));
        $page->setAttribute('isDefault', (string) $page->id === $this->resolvedDefaultPageId($user));
        $page->setAttribute('isAdded', in_array((string) $page->id, $this->addedPageIds($user), true));
        $page->setAttribute('criticalCount', $this->criticalCardCount($page));

        return $page;
    }

    public function applyCardFlags(User $user, Status $status): Status
    {
        $canEdit = $this->canEditCard($user, $status);
        $status->setAttribute('canEdit', $canEdit);
        $status->setAttribute('canDelete', $canEdit);

        return $status;
    }

    /**
     * @return Collection<int, StatusPage>
     */
    public function availablePages(User $user): Collection
    {
        $adminPage = $this->ensureAdminDefaultPage();
        $addedIds = $this->addedPageIds($user);

        return StatusPage::query()
            ->where(function (Builder $query) use ($user, $adminPage, $addedIds) {
                $query->where('_id', $adminPage->id)
                    ->orWhere('ownerId', (string) $user->id);

                if ($addedIds !== []) {
                    $query->orWhereIn('_id', $addedIds);
                }
            })
            ->orderBy('name')
            ->get()
            ->filter(fn (StatusPage $page) => $this->canView($user, $page) || $page->isAdminDefault() || (string) $page->ownerId === (string) $user->id)
            ->values()
            ->map(fn (StatusPage $page) => $this->applyPageFlags($user, $page));
    }

    /**
     * @return Collection<int, StatusPage>
     */
    public function globalPagesFromOthers(User $user): Collection
    {
        $this->ensureAdminDefaultPage();

        return StatusPage::query()
            ->where('isGlobal', true)
            ->whereNotNull('ownerId')
            ->where('ownerId', '!=', (string) $user->id)
            ->orderBy('name')
            ->get()
            ->map(fn (StatusPage $page) => $this->applyPageFlags($user, $page));
    }

    /**
     * @param  array{name: string, isGlobal: bool}  $data
     */
    public function createPage(User $user, array $data): StatusPage
    {
        $page = StatusPage::create([
            'name' => $data['name'],
            'isGlobal' => (bool) $data['isGlobal'],
            'ownerId' => (string) $user->id,
            'cardIds' => [],
        ]);

        return $this->applyPageFlags($user, $page);
    }

    /**
     * @param  array{name?: string, isGlobal?: bool}  $data
     */
    public function updatePage(User $user, StatusPage $page, array $data): StatusPage
    {
        if (array_key_exists('name', $data)) {
            $page->name = $data['name'];
        }

        if (array_key_exists('isGlobal', $data) && ! $page->isAdminDefault()) {
            $wasGlobal = (bool) $page->isGlobal;
            $page->isGlobal = (bool) $data['isGlobal'];

            if ($wasGlobal && ! $page->isGlobal) {
                $page->save();
                $this->detachPageFromOtherUsers($page);
            }
        }

        if ($page->isAdminDefault()) {
            $page->isGlobal = true;
            $page->ownerId = null;
        }

        $page->save();

        return $this->applyPageFlags($user, $page->fresh());
    }

    public function deletePage(StatusPage $page): void
    {
        Status::query()->where('statusPageId', (string) $page->id)->delete();
        $this->detachPageFromOtherUsers($page);
        $page->delete();
    }

    public function addPage(User $user, StatusPage $page): StatusPage
    {
        $addedIds = $this->addedPageIds($user);
        $pageId = (string) $page->id;

        if (! in_array($pageId, $addedIds, true)) {
            $addedIds[] = $pageId;
            $user->addedStatusPageIds = $addedIds;
            $user->save();
        }

        return $this->applyPageFlags($user, $page);
    }

    public function removeAddedPage(User $user, StatusPage $page): void
    {
        $pageId = (string) $page->id;
        $user->addedStatusPageIds = array_values(array_filter(
            $this->addedPageIds($user),
            fn (string $addedId) => $addedId !== $pageId,
        ));

        if ((string) $user->defaultStatusPageId === $pageId) {
            $user->defaultStatusPageId = null;
        }

        $layouts = $user->statusPageLayouts ?? [];
        unset($layouts[$pageId]);
        $user->statusPageLayouts = $layouts;
        $user->save();
    }

    public function setDefaultPage(User $user, StatusPage $page): StatusPage
    {
        $adminPage = $this->ensureAdminDefaultPage();
        $user->defaultStatusPageId = $page->isAdminDefault() || (string) $page->id === (string) $adminPage->id
            ? null
            : (string) $page->id;
        $user->save();

        return $this->applyPageFlags($user, $page);
    }

    public function defaultPage(User $user): StatusPage
    {
        $adminPage = $this->ensureAdminDefaultPage();
        $page = StatusPage::query()->where('_id', $this->resolvedDefaultPageId($user))->first() ?? $adminPage;

        if (! $this->isAvailable($user, $page)) {
            $user->defaultStatusPageId = null;
            $user->save();
            $page = $adminPage;
        }

        return $this->applyPageFlags($user, $page);
    }

    /**
     * @param  list<string>  $cardIds
     */
    public function saveLayout(User $user, StatusPage $page, array $cardIds): StatusPage
    {
        $layouts = $user->statusPageLayouts ?? [];
        $layouts[(string) $page->id] = array_values($cardIds);
        $user->statusPageLayouts = $layouts;
        $user->save();

        return $this->applyPageFlags($user, $page);
    }

    /**
     * @return Collection<int, Status>
     */
    public function orderedCards(User $user, StatusPage $page): Collection
    {
        $pageCardIds = array_map('strval', $page->cardIds ?? []);
        $layout = $user->statusPageLayouts[(string) $page->id] ?? null;
        $orderedIds = $pageCardIds;

        if (is_array($layout) && $layout !== []) {
            $layoutIds = array_values(array_intersect(array_map('strval', $layout), $pageCardIds));
            $orderedIds = [...$layoutIds, ...array_values(array_diff($pageCardIds, $layoutIds))];
        }

        $cards = Status::query()
            ->where('statusPageId', (string) $page->id)
            ->get()
            ->keyBy(fn (Status $card) => (string) $card->id);

        return collect($orderedIds)
            ->map(fn (string $cardId) => $cards->get($cardId))
            ->filter()
            ->values()
            ->map(fn (Status $card) => $this->applyCardFlags($user, $card));
    }

    public function isAvailable(User $user, StatusPage $page): bool
    {
        if ($page->isAdminDefault() || (string) $page->ownerId === (string) $user->id) {
            return true;
        }

        return $page->isGlobal && in_array((string) $page->id, $this->addedPageIds($user), true);
    }

    /**
     * @param  array{statusPageId: string, name: string, tags: list<string>}  $data
     */
    public function createCard(User $user, StatusPage $page, array $data): Status
    {
        $tags = collect($data['tags'])->map(fn ($item) => trim((string) $item))->unique()->values()->all();

        $status = Status::create([
            'name' => $data['name'],
            'tags' => $tags,
            'statusPageId' => (string) $page->id,
            'ownerId' => $page->ownerId ?? (string) $user->id,
            'criticalCount' => 0,
            'warningCount' => 0,
            'state' => AlertRule::RESOlVED,
        ]);

        $this->appendCard($page, $status);

        return $this->applyCardFlags($user, $status);
    }

    /**
     * @param  array{name: string, tags: list<string>}  $data
     */
    public function updateCard(User $user, Status $status, array $data): Status
    {
        $status->name = $data['name'];
        $status->tags = collect($data['tags'])->map(fn ($item) => trim((string) $item))->unique()->values()->all();
        $status->save();

        return $this->applyCardFlags($user, $status);
    }

    public function deleteCard(Status $status): void
    {
        $page = StatusPage::query()->where('_id', $status->statusPageId)->first();

        if ($page !== null) {
            $this->removeCard($page, $status);
        }

        $status->delete();
    }

    public function visibleCardsQuery(User $user): Builder
    {
        $this->ensureAdminDefaultPage();

        if ($user->isAdmin()) {
            return Status::query();
        }

        $pageIds = $this->availablePages($user)
            ->map(fn (StatusPage $page) => (string) $page->id)
            ->all();

        return Status::query()->whereIn('statusPageId', $pageIds);
    }

    /**
     * @return Collection<int, Status>
     */
    public function adminDefaultCards(): Collection
    {
        $page = $this->ensureAdminDefaultPage();
        $cards = Status::query()
            ->where('statusPageId', (string) $page->id)
            ->get()
            ->keyBy(fn (Status $card) => (string) $card->id);

        $ordered = collect(array_map('strval', $page->cardIds ?? []))
            ->map(fn (string $cardId) => $cards->get($cardId))
            ->filter()
            ->values();

        return $ordered->isNotEmpty() ? $ordered : $cards->values();
    }

    public function criticalCardCount(StatusPage $page): int
    {
        return Status::query()
            ->where('statusPageId', (string) $page->id)
            ->where('state', AlertRule::CRITICAL)
            ->count();
    }

    public function canViewCard(User $user, Status $card): bool
    {
        $page = StatusPage::query()->where('_id', $card->statusPageId)->first();

        return $page === null ? $user->isAdmin() : $this->canView($user, $page);
    }

    public function canEditCard(User $user, Status $card): bool
    {
        $page = StatusPage::query()->where('_id', $card->statusPageId)->first();

        return $page === null ? $user->isAdmin() : $this->canEdit($user, $page);
    }

    public function deleteOwnedData(User $user): void
    {
        foreach (StatusPage::query()->where('ownerId', (string) $user->id)->get() as $page) {
            $this->deletePage($page);
        }
    }

    public function appendCard(StatusPage $page, Status $card): void
    {
        $cardIds = array_map('strval', $page->cardIds ?? []);
        $cardId = (string) $card->id;

        if (! in_array($cardId, $cardIds, true)) {
            $cardIds[] = $cardId;
            $page->cardIds = $cardIds;
            $page->save();
        }
    }

    public function removeCard(StatusPage $page, Status $card): void
    {
        $cardId = (string) $card->id;
        $page->cardIds = array_values(array_filter(
            array_map('strval', $page->cardIds ?? []),
            fn (string $existingId) => $existingId !== $cardId,
        ));
        $page->save();

        foreach (User::query()->get() as $user) {
            $layouts = $user->statusPageLayouts ?? [];
            $pageId = (string) $page->id;

            if (! isset($layouts[$pageId]) || ! is_array($layouts[$pageId])) {
                continue;
            }

            $layouts[$pageId] = array_values(array_filter(
                array_map('strval', $layouts[$pageId]),
                fn (string $existingId) => $existingId !== $cardId,
            ));
            $user->statusPageLayouts = $layouts;
            $user->save();
        }
    }

    private function attachOrphanCards(StatusPage $page): void
    {
        $cardIds = array_map('strval', $page->cardIds ?? []);
        $changed = false;

        foreach (Status::query()->get() as $status) {
            if ($status->statusPageId !== null && $status->statusPageId !== '') {
                continue;
            }

            $status->statusPageId = (string) $page->id;
            $status->save();
            $cardIds[] = (string) $status->id;
            $changed = true;
        }

        if ($changed) {
            $page->cardIds = array_values(array_unique($cardIds));
            $page->save();
        }
    }

    private function detachPageFromOtherUsers(StatusPage $page): void
    {
        $pageId = (string) $page->id;

        foreach (User::query()->get() as $user) {
            $addedIds = array_map('strval', $user->addedStatusPageIds ?? []);
            $changed = false;

            if (in_array($pageId, $addedIds, true)) {
                $user->addedStatusPageIds = array_values(array_filter(
                    $addedIds,
                    fn (string $addedId) => $addedId !== $pageId,
                ));
                $changed = true;
            }

            if ((string) $user->defaultStatusPageId === $pageId) {
                $user->defaultStatusPageId = null;
                $changed = true;
            }

            $layouts = $user->statusPageLayouts ?? [];
            if (isset($layouts[$pageId])) {
                unset($layouts[$pageId]);
                $user->statusPageLayouts = $layouts;
                $changed = true;
            }

            if ($changed) {
                $user->save();
            }
        }
    }

    /**
     * @return list<string>
     */
    private function addedPageIds(User $user): array
    {
        return array_values(array_map('strval', $user->addedStatusPageIds ?? []));
    }

    private function resolvedDefaultPageId(User $user): string
    {
        $adminPage = $this->ensureAdminDefaultPage();

        if ($user->defaultStatusPageId === null || $user->defaultStatusPageId === '') {
            return (string) $adminPage->id;
        }

        return (string) $user->defaultStatusPageId;
    }
}
