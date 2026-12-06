class User < ApplicationRecord
  belongs_to :dealer_region

  has_many :deals, through: :dealer_region

  validates :email, presence: true, uniqueness: true
  validates :api_token, presence: true, uniqueness: true

  before_validation :assign_api_token, on: :create

  def self.authenticate(token)
    return nil if token.blank?

    find_by(api_token: token)
  end

  def as_json(*)
    { id: id, email: email, name: name, dealer_region: dealer_region.code, role: role }
  end

  private

  def assign_api_token
    self.api_token ||= SecureRandom.hex(24)
  end
end
