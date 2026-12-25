<?php

use App\Models\Status;
use App\Models\StatusPage;
use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\Schema;
use MongoDB\Laravel\Schema\Blueprint;

return new class extends Migration
{
    /**
     * Run the migrations.
     */
    public function up(): void
    {
        Schema::table('status_pages', function (Blueprint $table) {
            $table->index('ownerId');
            $table->index('isGlobal');
            $table->index('name');
        });

        Schema::table('statuses', function (Blueprint $table) {
            $table->index('statusPageId');
            $table->index('ownerId');
        });

        $adminPage = StatusPage::query()
            ->whereNull('ownerId')
            ->where('isGlobal', true)
            ->first();

        if ($adminPage === null) {
            $adminPage = StatusPage::create([
                'name' => 'Status',
                'isGlobal' => true,
                'ownerId' => null,
                'cardIds' => [],
            ]);
        }

        $cardIds = [];

        foreach (Status::query()->get() as $status) {
            if ($status->statusPageId === null || $status->statusPageId === '') {
                $status->statusPageId = (string) $adminPage->id;
                $status->save();
            }

            if ((string) $status->statusPageId === (string) $adminPage->id) {
                $cardIds[] = (string) $status->id;
            }
        }

        $adminPage->cardIds = array_values(array_unique($cardIds));
        $adminPage->save();
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('status_pages', function (Blueprint $table) {
            $table->dropIndex(['ownerId']);
            $table->dropIndex(['isGlobal']);
            $table->dropIndex(['name']);
        });

        Schema::table('statuses', function (Blueprint $table) {
            $table->dropIndex(['statusPageId']);
            $table->dropIndex(['ownerId']);
        });
    }
};
