class Submission < ApplicationRecord
  SERVICES = %w[dmv elt ppsa].freeze

  belongs_to :deal

  validates :kind, :path, :idempotency_key, presence: true
  validates :service, inclusion: { in: SERVICES }

  scope :sent, -> { where(status: "sent") }

  def sent?
    status == "sent"
  end
end
