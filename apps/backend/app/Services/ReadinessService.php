<?php

namespace App\Services;

use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Redis;
use Laravel\Horizon\Contracts\MasterSupervisorRepository;
use Throwable;

class ReadinessService
{
    public function __construct(private readonly MasterSupervisorRepository $masters) {}

    /**
     * @return array{database: bool, redis: bool, horizon: bool}
     */
    public function checks(): array
    {
        return [
            'database' => $this->database(),
            'redis' => $this->redis(),
            'horizon' => $this->horizon(),
        ];
    }

    public function database(): bool
    {
        try {
            DB::connection()->getDatabase()->command(['ping' => 1]);

            return true;
        } catch (Throwable) {
            return false;
        }
    }

    public function redis(): bool
    {
        try {
            Redis::ping();

            return true;
        } catch (Throwable) {
            return false;
        }
    }

    /**
     * Matches `horizon:status`: no fresh master heartbeat is inactive, and a
     * paused master is not processing jobs. The heartbeat lives in Redis, so
     * this process does not have to be the Horizon process.
     */
    public function horizon(): bool
    {
        try {
            $masters = collect($this->masters->all());

            if ($masters->isEmpty()) {
                return false;
            }

            return $masters->every(fn (object $master): bool => $master->status !== 'paused');
        } catch (Throwable) {
            return false;
        }
    }
}
