class DealerRegion < ApplicationRecord
  has_many :users
  has_many :deals

  validates :code, presence: true, uniqueness: true
end
