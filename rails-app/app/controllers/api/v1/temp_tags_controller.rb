module Api
  module V1
    class TempTagsController < BaseController
      def reissue
        tag = TempTagReissuer.new(find_deal!).call
        render json: tag.as_api_json, status: :created
      rescue TempTagReissuer::NotEligible => e
        render json: { error: e.message }, status: :unprocessable_entity
      end
    end
  end
end
