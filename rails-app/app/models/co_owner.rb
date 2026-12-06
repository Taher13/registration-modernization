class CoOwner < ApplicationRecord
  belongs_to :deal

  validates :full_name, presence: true
end
