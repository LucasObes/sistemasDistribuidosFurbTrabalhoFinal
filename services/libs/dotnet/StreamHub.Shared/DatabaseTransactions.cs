using Npgsql;

namespace StreamHub.Shared;

public static class Db
{
    /// <summary>Abre conexão + transação, executa e faz commit.</summary>
    public static async Task InTransactionAsync(this NpgsqlDataSource db, Func<NpgsqlConnection, NpgsqlTransaction, Task> work, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await using var tx = await conn.BeginTransactionAsync(ct);
        await work(conn, tx);
        await tx.CommitAsync(ct);
    }
}
