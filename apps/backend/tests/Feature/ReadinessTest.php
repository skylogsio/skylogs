<?php

use App\Services\ReadinessService;

describe('GET /ready', function () {
    it('returns 200 when every dependency is ready', function () {
        $this->mock(ReadinessService::class, function ($mock) {
            $mock->shouldReceive('checks')->once()->andReturn([
                'database' => true,
                'redis' => true,
                'horizon' => true,
            ]);
        });

        $this->get('/ready')
            ->assertSuccessful()
            ->assertExactJson([
                'status' => true,
                'database' => true,
                'redis' => true,
                'horizon' => true,
            ])
            ->assertHeader('Cache-Control', 'no-store, private');
    });

    it('returns 503 when the database is unreachable', function () {
        $this->mock(ReadinessService::class, function ($mock) {
            $mock->shouldReceive('checks')->once()->andReturn([
                'database' => false,
                'redis' => true,
                'horizon' => true,
            ]);
        });

        $this->get('/ready')
            ->assertServiceUnavailable()
            ->assertExactJson([
                'status' => false,
                'database' => false,
                'redis' => true,
                'horizon' => true,
            ])
            ->assertHeader('Cache-Control', 'no-store, private');
    });
});
