<?php

namespace App\Http\Controllers;

use App\Services\ReadinessService;
use Illuminate\Http\JsonResponse;

class ReadinessController extends Controller
{
    public function __construct(private readonly ReadinessService $readiness) {}

    public function __invoke(): JsonResponse
    {
        $checks = $this->readiness->checks();
        $healthy = ! in_array(false, $checks, true);

        return response()
            ->json([
                'status' => $healthy,
                ...$checks,
            ], $healthy ? 200 : 503)
            ->header('Cache-Control', 'no-store');
    }
}
