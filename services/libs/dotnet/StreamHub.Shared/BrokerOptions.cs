namespace StreamHub.Shared;

public sealed class BrokerOptions
{
    public string Driver { get; set; } = "rabbitmq";
    public string Url { get; set; } = string.Empty;
    public string Exchange { get; set; } = "events";
}
