class DmvGateway < GovHttpClient
  def self.base_url
    Rails.configuration.x.mock_dmv_url
  end
end
