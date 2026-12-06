require "net/http"

class GovHttpClient
  Response = Struct.new(:status, :body) do
    def success?
      status.between?(200, 299)
    end
  end

  USER_AGENT = "registration-rails/7.1".freeze

  def initialize(base_url = self.class.base_url)
    @base_url = URI(base_url)
  end

  def post(path, payload, idempotency_key:)
    request = Net::HTTP::Post.new(path)
    request["Content-Type"] = "application/json"
    request["User-Agent"] = USER_AGENT
    request["Idempotency-Key"] = idempotency_key
    request.body = payload.to_json

    response = Net::HTTP.start(@base_url.host, @base_url.port, open_timeout: 2, read_timeout: 10) do |http|
      http.request(request)
    end
    Response.new(response.code.to_i, parse(response.body))
  end

  private

  def parse(body)
    JSON.parse(body.presence || "{}")
  rescue JSON::ParserError
    { "raw" => body }
  end
end
