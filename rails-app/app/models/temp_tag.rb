class TempTag < ApplicationRecord
  belongs_to :deal

  validates :issued_on, :expires_on, presence: true

  def as_api_json
    { tag_number: tag_number, issued_on: issued_on.iso8601, expires_on: expires_on.iso8601, reason: reason }
  end
end
