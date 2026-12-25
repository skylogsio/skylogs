<?php

namespace App\Models;

use MongoDB\Laravel\Relations\BelongsTo;
use MongoDB\Laravel\Relations\HasMany;

class StatusPage extends BaseModel
{
    public $timestamps = true;

    protected $guarded = ['id', '_id'];

    protected $attributes = [
        'isGlobal' => false,
        'cardIds' => [],
    ];

    /**
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'isGlobal' => 'boolean',
        ];
    }

    public function owner(): BelongsTo
    {
        return $this->belongsTo(User::class, 'ownerId', '_id');
    }

    public function cards(): HasMany
    {
        return $this->hasMany(Status::class, 'statusPageId', '_id');
    }

    public function isAdminDefault(): bool
    {
        return $this->ownerId === null && $this->isGlobal;
    }
}
