<?php

namespace App\Models;

use MongoDB\Laravel\Relations\BelongsTo;

class Status extends BaseModel
{
    public $timestamps = true;

    protected $guarded = ['id', '_id'];

    public const ALERT_RULE = 'ALERT_RULE';

    public const ALERT_CONTENT = 'ALERT_CONTENT';

    public function statusPage(): BelongsTo
    {
        return $this->belongsTo(StatusPage::class, 'statusPageId', '_id');
    }
}
