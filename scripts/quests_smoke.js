const {exists,hasAll,ok}=require('./_p10check');
exists('internal/server/quests.go');
hasAll('internal/server/quests.go',['DailyQuest','RecordEvent','Claim']);
hasAll('internal/server/handlers.go',['/api/quests/today','/api/quests/claim']);
ok('quests');
