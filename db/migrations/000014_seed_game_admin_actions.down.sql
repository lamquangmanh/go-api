UPDATE actions
SET deleted_at = NOW()
WHERE url = '/admin/games'
   OR (url = '/graphql' AND method IN (
       'adminGames', 'adminGame', 'createGame', 'updateGame', 'setGamePublication', 'deleteGame'
   ));
