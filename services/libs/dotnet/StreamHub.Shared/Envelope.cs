using System.Text.Json;

namespace StreamHub.Shared;

/// <summary>Envelope obrigatório de toda mensagem (contracts/envelope.schema.json).</summary>
public sealed record Envelope(
    string MessageId,
    string CorrelationId,
    string Type,
    int Version,
    DateTimeOffset OccurredAt,
    JsonElement Payload)
{
    public static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web);

    public static Envelope Create<T>(string type, string correlationId, T payload) =>
        new(Guid.NewGuid().ToString(), correlationId, type, 1, DateTimeOffset.UtcNow,
            JsonSerializer.SerializeToElement(payload, Json));

    /// <summary>Lê o payload; lança InvalidPayloadException se for inválido (mensagem venenosa).</summary>
    public T Decode<T>() where T : IValidatable
    {
        T? value;

        try
        {
            value = Payload.Deserialize<T>(Json);
        }
        catch (JsonException ex)
        {
            throw new InvalidPayloadException(ex.Message);
        }

        if (value is null) throw new InvalidPayloadException("empty payload");
        value.Validate();
        return value;
    }
}

public interface IValidatable
{
    void Validate();
}

public sealed class InvalidPayloadException(string message) : Exception(message);
