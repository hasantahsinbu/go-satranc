const {exists,hasAll,ok}=require('./_p10check');
exists('internal/server/league.go'); exists('web/leagues.html'); exists('web/pages/leagues.js');
hasAll('internal/server/league.go',['Bronz','Gümüş','Altın','Platin','Zümrüt','Elmas']);
hasAll('internal/server/handlers.go',['/api/leagues/me','/api/leagues/standings','/api/leagues/join']);
hasAll('web/leagues.html',['leagueStandings','leagueJoinBtn','leagueCountdown']);
ok('leagues');
