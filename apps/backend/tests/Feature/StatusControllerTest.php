<?php

use App\Enums\Constants;
use App\Models\Status;
use App\Models\StatusPage;
use App\Services\StatusService;
use Tests\Support\TeamTestData;

describe('StatusController', function () {
    beforeEach(function () {
        $this->member = TeamTestData::createUser(Constants::ROLE_MEMBER);
        $this->otherMember = TeamTestData::createUser(Constants::ROLE_MEMBER);
        $this->pages = [];
        $this->cards = [];
        $this->adminPage = app(StatusService::class)->ensureAdminDefaultPage();
    });

    afterEach(function () {
        foreach ($this->cards as $card) {
            $card?->delete();
        }

        foreach ($this->pages as $page) {
            if ($page === null) {
                continue;
            }

            Status::query()->where('statusPageId', (string) $page->id)->delete();
            $page->delete();
        }

        foreach ([$this->member, $this->otherMember] as $user) {
            TeamTestData::deleteUser($user);
        }
    });

    it('returns only admin default page cards from the unauthenticated dashboard', function () {
        $adminCard = Status::create([
            'name' => 'Admin card '.uniqid(),
            'tags' => ['core'],
            'statusPageId' => (string) $this->adminPage->id,
            'ownerId' => null,
        ]);
        $this->cards[] = $adminCard;
        $this->adminPage->cardIds = array_values(array_unique([
            ...array_map('strval', $this->adminPage->cardIds ?? []),
            (string) $adminCard->id,
        ]));
        $this->adminPage->save();

        $privatePage = StatusPage::create([
            'name' => 'Private dashboard '.uniqid(),
            'isGlobal' => false,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $privatePage;

        $privateCard = Status::create([
            'name' => 'Private card '.uniqid(),
            'tags' => ['secret'],
            'statusPageId' => (string) $privatePage->id,
            'ownerId' => (string) $this->member->id,
        ]);
        $this->cards[] = $privateCard;

        $ids = collect($this->getJson('/api/v1/status/all')->assertSuccessful()->json())
            ->pluck('id');

        expect($ids)->toContain((string) $adminCard->id)
            ->and($ids)->not->toContain((string) $privateCard->id);
    });

    it('prevents a member from creating a card on another user page', function () {
        $page = StatusPage::create([
            'name' => 'Other page '.uniqid(),
            'isGlobal' => true,
            'ownerId' => (string) $this->otherMember->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $page;

        $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status', [
                'statusPageId' => (string) $page->id,
                'name' => 'Nope',
                'tags' => ['x'],
            ])
            ->assertForbidden();
    });
});
