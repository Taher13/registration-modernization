class PpsaClient < GovHttpClient
  def self.base_url
    Rails.configuration.x.mock_ppsa_url
  end
end
