<?php

use App\Enums\Constants;
use App\Models\Status;
use App\Models\StatusPage;
use App\Services\StatusService;
use Tests\Support\TeamTestData;

describe('StatusPageController', function () {
    beforeEach(function () {
        $this->owner = TeamTestData::createUser(Constants::ROLE_OWNER);
        $this->manager = TeamTestData::createUser(Constants::ROLE_MANAGER);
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

        foreach ([$this->owner, $this->manager, $this->member, $this->otherMember] as $user) {
            TeamTestData::deleteUser($user);
        }
    });

    it('lets a member create a named page with isGlobal true or false and cards on that page', function (bool $isGlobal) {
        $response = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status-page', [
                'name' => 'Member page '.uniqid(),
                'isGlobal' => $isGlobal,
            ])
            ->assertCreated()
            ->assertJsonPath('data.isGlobal', $isGlobal)
            ->assertJsonPath('data.ownerId', (string) $this->member->id)
            ->assertJsonPath('data.canEdit', true);

        $page = StatusPage::find($response->json('data.id'));
        $this->pages[] = $page;

        $cardResponse = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status', [
                'statusPageId' => (string) $page->id,
                'name' => 'API card',
                'tags' => ['api'],
            ])
            ->assertCreated()
            ->assertJsonPath('data.statusPageId', (string) $page->id);

        $this->cards[] = Status::find($cardResponse->json('data.id'));
    })->with([
        'isGlobal true' => [true],
        'isGlobal false' => [false],
    ]);

    it('hides an isGlobal false page from another member and lists other users isGlobal pages', function () {
        $private = StatusPage::create([
            'name' => 'Private '.uniqid(),
            'isGlobal' => false,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $shared = StatusPage::create([
            'name' => 'Shared '.uniqid(),
            'isGlobal' => true,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $private;
        $this->pages[] = $shared;

        $this->actingAs($this->otherMember, 'api')
            ->getJson('/api/v1/status-page/'.$private->id)
            ->assertForbidden();

        $global = $this->actingAs($this->otherMember, 'api')
            ->getJson('/api/v1/status-page/global')
            ->assertSuccessful()
            ->json('data');

        $ids = collect($global)->pluck('id')->all();

        expect($ids)->toContain((string) $shared->id)
            ->and($ids)->not->toContain((string) $private->id);

        $this->actingAs($this->otherMember, 'api')
            ->postJson('/api/v1/status-page/'.$shared->id.'/add')
            ->assertSuccessful()
            ->assertJsonPath('data.id', (string) $shared->id)
            ->assertJsonPath('data.ownerId', (string) $this->member->id)
            ->assertJsonPath('data.canEdit', false);

        $available = collect($this->actingAs($this->otherMember, 'api')
            ->getJson('/api/v1/status-page')
            ->assertSuccessful()
            ->json('data'))->pluck('id');

        expect($available)->toContain((string) $shared->id);
    });

    it('uses the admin default page until the user chooses another available page', function () {
        $this->actingAs($this->member, 'api')
            ->getJson('/api/v1/status-page/default')
            ->assertSuccessful()
            ->assertJsonPath('data.id', (string) $this->adminPage->id)
            ->assertJsonPath('data.isDefault', true);

        $pageResponse = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status-page', [
                'name' => 'Personal default '.uniqid(),
                'isGlobal' => false,
            ])
            ->assertCreated();

        $page = StatusPage::find($pageResponse->json('data.id'));
        $this->pages[] = $page;

        $this->actingAs($this->member, 'api')
            ->putJson('/api/v1/status-page/default', [
                'statusPageId' => (string) $page->id,
            ])
            ->assertSuccessful()
            ->assertJsonPath('data.id', (string) $page->id)
            ->assertJsonPath('data.isDefault', true);

        $this->actingAs($this->otherMember, 'api')
            ->getJson('/api/v1/status-page/default')
            ->assertSuccessful()
            ->assertJsonPath('data.id', (string) $this->adminPage->id);
    });

    it('returns the caller layout order on the default page', function () {
        $pageResponse = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status-page', [
                'name' => 'Layout page '.uniqid(),
                'isGlobal' => false,
            ])
            ->assertCreated();

        $page = StatusPage::find($pageResponse->json('data.id'));
        $this->pages[] = $page;

        $first = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status', [
                'statusPageId' => (string) $page->id,
                'name' => 'First card',
                'tags' => ['one'],
            ])
            ->assertCreated();
        $second = $this->actingAs($this->member, 'api')
            ->postJson('/api/v1/status', [
                'statusPageId' => (string) $page->id,
                'name' => 'Second card',
                'tags' => ['two'],
            ])
            ->assertCreated();

        $this->cards[] = Status::find($first->json('data.id'));
        $this->cards[] = Status::find($second->json('data.id'));

        $this->actingAs($this->member, 'api')
            ->putJson('/api/v1/status-page/'.$page->id.'/layout', [
                'cardIds' => [$second->json('data.id'), $first->json('data.id')],
            ])
            ->assertSuccessful();

        $this->actingAs($this->member, 'api')
            ->putJson('/api/v1/status-page/default', [
                'statusPageId' => (string) $page->id,
            ])
            ->assertSuccessful();

        $this->actingAs($this->member, 'api')
            ->getJson('/api/v1/status-page/default')
            ->assertSuccessful()
            ->assertJsonPath('data.cards.0.id', $second->json('data.id'))
            ->assertJsonPath('data.cards.1.id', $first->json('data.id'));
    });

    it('keeps layout personal to each user', function () {
        $page = StatusPage::create([
            'name' => 'Shared layout '.uniqid(),
            'isGlobal' => true,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $page;

        $first = Status::create([
            'name' => 'Alpha',
            'tags' => ['a'],
            'statusPageId' => (string) $page->id,
            'ownerId' => (string) $this->member->id,
        ]);
        $second = Status::create([
            'name' => 'Beta',
            'tags' => ['b'],
            'statusPageId' => (string) $page->id,
            'ownerId' => (string) $this->member->id,
        ]);
        $this->cards[] = $first;
        $this->cards[] = $second;
        $page->cardIds = [(string) $first->id, (string) $second->id];
        $page->save();

        $this->actingAs($this->otherMember, 'api')
            ->postJson('/api/v1/status-page/'.$page->id.'/add')
            ->assertSuccessful();

        $this->actingAs($this->otherMember, 'api')
            ->putJson('/api/v1/status-page/'.$page->id.'/layout', [
                'cardIds' => [(string) $second->id, (string) $first->id],
            ])
            ->assertSuccessful()
            ->assertJsonPath('data.cards.0.id', (string) $second->id);

        $this->actingAs($this->member, 'api')
            ->getJson('/api/v1/status-page/'.$page->id)
            ->assertSuccessful()
            ->assertJsonPath('data.cards.0.id', (string) $first->id)
            ->assertJsonPath('data.cards.1.id', (string) $second->id);
    });

    it('prevents a member from editing the admin default page or another user isGlobal page', function () {
        $shared = StatusPage::create([
            'name' => 'Owned '.uniqid(),
            'isGlobal' => true,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $shared;

        $this->actingAs($this->member, 'api')
            ->putJson('/api/v1/status-page/'.$this->adminPage->id, [
                'name' => 'Hacked',
            ])
            ->assertForbidden();

        $this->actingAs($this->otherMember, 'api')
            ->postJson('/api/v1/status-page/'.$shared->id.'/add')
            ->assertSuccessful();

        $this->actingAs($this->otherMember, 'api')
            ->putJson('/api/v1/status-page/'.$shared->id, [
                'name' => 'Stolen',
            ])
            ->assertForbidden();
    });

    it('lets owner and manager edit any page and card', function () {
        $page = StatusPage::create([
            'name' => 'Member owned '.uniqid(),
            'isGlobal' => false,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $page;

        $card = Status::create([
            'name' => 'Member card',
            'tags' => ['ops'],
            'statusPageId' => (string) $page->id,
            'ownerId' => (string) $this->member->id,
        ]);
        $this->cards[] = $card;
        $page->cardIds = [(string) $card->id];
        $page->save();

        $this->actingAs($this->manager, 'api')
            ->putJson('/api/v1/status-page/'.$page->id, [
                'name' => 'Manager renamed',
                'isGlobal' => true,
            ])
            ->assertSuccessful()
            ->assertJsonPath('data.name', 'Manager renamed');

        $this->actingAs($this->owner, 'api')
            ->putJson('/api/v1/status/'.$card->id, [
                'name' => 'Owner renamed card',
                'tags' => ['ops'],
            ])
            ->assertSuccessful()
            ->assertJsonPath('data.name', 'Owner renamed card');
    });

    it('includes the critical card count when pages are shown', function () {
        $page = StatusPage::create([
            'name' => 'Critical count '.uniqid(),
            'isGlobal' => false,
            'ownerId' => (string) $this->member->id,
            'cardIds' => [],
        ]);
        $this->pages[] = $page;

        $critical = Status::create([
            'name' => 'Critical card',
            'tags' => ['crit'],
            'statusPageId' => (string) $page->id,
            'ownerId' => (string) $this->member->id,
            'state' => 'critical',
        ]);
        $warning = Status::create([
            'name' => 'Warning card',
            'tags' => ['warn'],
            'statusPageId' => (string) $page->id,
            'ownerId' => (string) $this->member->id,
            'state' => 'warning',
        ]);
        $this->cards[] = $critical;
        $this->cards[] = $warning;
        $page->cardIds = [(string) $critical->id, (string) $warning->id];
        $page->save();

        $listed = collect($this->actingAs($this->member, 'api')
            ->getJson('/api/v1/status-page')
            ->assertSuccessful()
            ->json('data'))
            ->firstWhere('id', (string) $page->id);

        expect($listed['criticalCount'])->toBe(1);

        $this->actingAs($this->member, 'api')
            ->getJson('/api/v1/status-page/'.$page->id)
            ->assertSuccessful()
            ->assertJsonPath('data.criticalCount', 1);
    });
});
