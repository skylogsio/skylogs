<?php

use App\Services\ReadinessService;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Redis;
use Laravel\Horizon\Contracts\MasterSupervisorRepository;

describe('ReadinessService', function () {
    it('pings the application database', function () {
        expect(app(ReadinessService::class)->database())->toBeTrue();
    });

    it('reports the database down when the ping command throws', function () {
        $database = Mockery::mock();
        $database->shouldReceive('command')->once()->with(['ping' => 1])->andThrow(new RuntimeException('mongodb down'));

        $connection = Mockery::mock();
        $connection->shouldReceive('getDatabase')->once()->andReturn($database);

        DB::shouldReceive('connection')->once()->andReturn($connection);

        expect(app(ReadinessService::class)->database())->toBeFalse();
    });

    it('reports redis down when the ping throws', function () {
        Redis::shouldReceive('ping')->once()->andThrow(new RuntimeException('redis down'));

        expect(app(ReadinessService::class)->redis())->toBeFalse();
    });

    it('reports horizon down when no master has a fresh heartbeat', function () {
        $this->mock(MasterSupervisorRepository::class, function ($mock) {
            $mock->shouldReceive('all')->once()->andReturn([]);
        });

        expect(app(ReadinessService::class)->horizon())->toBeFalse();
    });

    it('reports horizon down when a master is paused', function () {
        $this->mock(MasterSupervisorRepository::class, function ($mock) {
            $mock->shouldReceive('all')->once()->andReturn([
                (object) ['status' => 'running'],
                (object) ['status' => 'paused'],
            ]);
        });

        expect(app(ReadinessService::class)->horizon())->toBeFalse();
    });

    it('reports horizon up when every master is running', function () {
        $this->mock(MasterSupervisorRepository::class, function ($mock) {
            $mock->shouldReceive('all')->once()->andReturn([
                (object) ['status' => 'running'],
            ]);
        });

        expect(app(ReadinessService::class)->horizon())->toBeTrue();
    });

    it('reports horizon down when the heartbeat store throws', function () {
        $this->mock(MasterSupervisorRepository::class, function ($mock) {
            $mock->shouldReceive('all')->once()->andThrow(new RuntimeException('redis down'));
        });

        expect(app(ReadinessService::class)->horizon())->toBeFalse();
    });
});
